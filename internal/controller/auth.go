package controller

import (
	"crypto/subtle"
	"errors"
	"mime"
	"net/http"
	"strings"
	"uuid"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v5"

	"starter-echo/internal/middleware"
	"starter-echo/internal/model"
)

const maxAuthBody = 16 << 10

type credentialsRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,max=128"`
}

type registrationRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,min=15,max=128"`
}

type fieldError struct {
	Field string `json:"field"`
	Code  string `json:"code"`
	Param string `json:"param,omitempty"`
}

func (h *Controller) Register(c *echo.Context) error {
	var input registrationRequest
	if err := decodeAuthBody(c, &input); err != nil {
		return err
	}
	input.Email = strings.TrimSpace(input.Email)
	if err := c.Validate(&input); err != nil {
		return validationError(err)
	}

	ctx := c.Request().Context()
	salt, hash, version, err := h.newPasswordHash(ctx, input.Password)
	if err != nil {
		return err
	}

	user, err := h.models.CreateUser(ctx, uuid.NewV7().String(), strings.ToLower(input.Email), salt, hash, version)
	if errors.Is(err, model.ErrEmailTaken) {
		return echo.NewHTTPError(http.StatusConflict, "Email is already registered")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, response{Status: statusOK, Data: user})
}

func (h *Controller) Login(c *echo.Context) error {
	var input credentialsRequest
	if err := decodeAuthBody(c, &input); err != nil {
		return err
	}
	input.Email = strings.TrimSpace(input.Email)
	if err := c.Validate(&input); err != nil {
		return validationError(err)
	}

	ctx := c.Request().Context()
	credentials, err := h.models.UserCredentials(ctx, strings.ToLower(input.Email))
	missing := errors.Is(err, model.ErrUserNotFound)
	if err != nil && !missing {
		return err
	}
	if missing {
		// Keep the password verification work comparable for unknown accounts.
		credentials.PasswordSalt = make([]byte, saltLength)
		credentials.PasswordHash = make([]byte, hashLength)
		credentials.PasswordVersion = currentPasswordVersion
	}

	hash, err := h.hashPassword(ctx, input.Password, credentials.PasswordSalt, credentials.PasswordVersion)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(hash, credentials.PasswordHash) != 1 || missing {
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid email or password")
	}
	if credentials.PasswordVersion != currentPasswordVersion {
		h.upgradePassword(c, credentials.UserID, credentials.PasswordVersion, input.Password)
	}

	tokens, err := h.startSession(credentials.UserID)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, response{Status: statusOK, Data: tokens})
}

func (h *Controller) Me(c *echo.Context) error {
	user, err := h.models.UserByID(c.Request().Context(), middleware.UserID(c))
	if errors.Is(err, model.ErrUserNotFound) {
		return echo.ErrUnauthorized
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, response{Status: statusOK, Data: user})
}

func decodeAuthBody(c *echo.Context, target any) error {
	request := c.Request()
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != echo.MIMEApplicationJSON {
		return echo.ErrUnsupportedMediaType
	}
	request.Body = http.MaxBytesReader(c.Response(), request.Body, maxAuthBody)
	if err := c.Echo().JSONSerializer.Deserialize(c, target); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return echo.ErrStatusRequestEntityTooLarge
		}
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid JSON body")
	}
	return nil
}

// validationError turns validator failures into a 422 with stable field codes.
// Other errors pass through unchanged.
func validationError(err error) error {
	var validationErrors validator.ValidationErrors
	if !errors.As(err, &validationErrors) {
		return err
	}
	fields := make([]fieldError, 0, len(validationErrors))
	for _, field := range validationErrors {
		fields = append(fields, fieldError{Field: field.Field(), Code: strings.ToUpper(field.Tag()), Param: field.Param()})
	}
	return &apiError{
		status:  http.StatusUnprocessableEntity,
		code:    "VALIDATION_FAILED",
		details: map[string]any{"fields": fields},
	}
}

// upgradePassword rehashes a verified password with the current scheme. The
// login has already succeeded, so a failure is logged and the user stays on
// the old scheme until the next login.
func (h *Controller) upgradePassword(c *echo.Context, userID string, oldVersion int16, password string) {
	ctx := c.Request().Context()
	salt, hash, version, err := h.newPasswordHash(ctx, password)
	if err == nil {
		err = h.models.UpdatePassword(ctx, userID, oldVersion, salt, hash, version)
	}
	if err != nil {
		c.Logger().WarnContext(ctx, "failed to upgrade password hash", "error", err)
	}
}
