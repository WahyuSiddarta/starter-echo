package controller

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/labstack/echo/v5"

	"starter-echo/internal/middleware"
	"starter-echo/internal/model"
)

const maxAuthBody = 16 << 10

// loginEmailRate limits login attempts per account, whatever IP they come
// from, so credential stuffing spread across many IPs still slows down. The
// per-IP limit is registered on the route.
var loginEmailRate = middleware.Rate{Requests: 10, Per: time.Hour, Burst: 10}

type credentialsRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,max=128"`
}

func (r *credentialsRequest) normalize() { r.Email = normalizeEmail(r.Email) }

type registrationRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,min=15,max=128"`
}

func (r *registrationRequest) normalize() { r.Email = normalizeEmail(r.Email) }

func normalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func (h *Controller) Register(c *echo.Context) error {
	input, err := bindJSON[registrationRequest](c, maxAuthBody)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	salt, hash, version, err := h.newPasswordHash(ctx, input.Password)
	if err != nil {
		return err
	}

	user, err := h.models.CreateUser(ctx, uuid.NewV7().String(), input.Email, salt, hash, version)
	if errors.Is(err, model.ErrEmailTaken) {
		return echo.NewHTTPError(http.StatusConflict, "Email is already registered")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, response{Status: statusOK, Data: user})
}

func (h *Controller) Login(c *echo.Context) error {
	input, err := bindJSON[credentialsRequest](c, maxAuthBody)
	if err != nil {
		return err
	}
	if err := h.rateLimits.Check(c, "auth.login.email", input.Email, loginEmailRate); err != nil {
		return err
	}

	ctx := c.Request().Context()
	credentials, err := h.models.UserCredentials(ctx, input.Email)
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
