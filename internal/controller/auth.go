package controller

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"mime"
	"net/http"
	"strings"
	"uuid"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v5"

	"starter-echo/internal/helper"
	"starter-echo/internal/middleware"
	"starter-echo/internal/model"
)

const maxAuthBody = 16 << 10

// UserStore is the user persistence required by the auth controller.
type UserStore interface {
	CreateUser(ctx context.Context, id, email string, salt, hash []byte) (model.User, error)
	UserCredentials(ctx context.Context, email string) (model.UserCredentials, error)
	UserByID(ctx context.Context, id string) (model.User, error)
}

type Auth struct {
	users     UserStore
	tokens    *helper.Tokens
	hashSlots chan struct{}
}

func NewAuth(users UserStore, tokens *helper.Tokens) *Auth {
	return &Auth{users: users, tokens: tokens, hashSlots: make(chan struct{}, 4)}
}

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

func (a *Auth) Register(c *echo.Context) error {
	var input registrationRequest
	if err := decodeAuthBody(c, &input); err != nil {
		return err
	}
	input.Email = strings.TrimSpace(input.Email)
	if err := c.Validate(&input); err != nil {
		return validationResponse(c, err)
	}

	ctx := c.Request().Context()
	salt := make([]byte, saltLength)
	rand.Read(salt)
	hash, err := a.hashPassword(ctx, input.Password, salt)
	if err != nil {
		return err
	}

	user, err := a.users.CreateUser(ctx, uuid.NewV7().String(), strings.ToLower(input.Email), salt, hash)
	if errors.Is(err, model.ErrEmailTaken) {
		return echo.NewHTTPError(http.StatusConflict, "Email is already registered")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, response{Status: statusOK, Data: user})
}

func (a *Auth) Login(c *echo.Context) error {
	var input credentialsRequest
	if err := decodeAuthBody(c, &input); err != nil {
		return err
	}
	input.Email = strings.TrimSpace(input.Email)
	if err := c.Validate(&input); err != nil {
		return validationResponse(c, err)
	}

	ctx := c.Request().Context()
	credentials, err := a.users.UserCredentials(ctx, strings.ToLower(input.Email))
	missing := errors.Is(err, model.ErrUserNotFound)
	if err != nil && !missing {
		return err
	}
	if missing {
		// Keep the password verification work comparable for unknown accounts.
		credentials.Salt = make([]byte, saltLength)
		credentials.Hash = make([]byte, hashLength)
	}

	hash, err := a.hashPassword(ctx, input.Password, credentials.Salt)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(hash, credentials.Hash) != 1 || missing {
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid email or password")
	}

	token, err := a.tokens.Issue(credentials.User.UserID)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, response{Status: statusOK, Data: token})
}

func (a *Auth) Me(c *echo.Context) error {
	user, err := a.users.UserByID(c.Request().Context(), middleware.AuthSubject(c))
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

func validationResponse(c *echo.Context, err error) error {
	var validationErrors validator.ValidationErrors
	if !errors.As(err, &validationErrors) {
		return err
	}
	fields := make([]fieldError, 0, len(validationErrors))
	for _, field := range validationErrors {
		fields = append(fields, fieldError{Field: field.Field(), Code: strings.ToUpper(field.Tag()), Param: field.Param()})
	}
	return c.JSON(http.StatusUnprocessableEntity, response{
		Status: statusErr,
		Data:   map[string]any{"code": "VALIDATION_FAILED", "fields": fields},
	})
}
