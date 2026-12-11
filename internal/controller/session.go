package controller

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"starter-echo/internal/helper"
)

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required,max=1024"`
}

// sessionTokens is what login returns.
type sessionTokens struct {
	AccessToken      string `json:"access_token"`
	TokenType        string `json:"token_type"`
	ExpiresIn        int64  `json:"expires_in"`
	RefreshToken     string `json:"refresh_token"`
	RefreshExpiresIn int64  `json:"refresh_expires_in"`
}

// startSession issues the tokens for a new login. Nothing is stored.
func (h *Controller) startSession(userID string) (sessionTokens, error) {
	access, err := h.tokens.Issue(userID)
	if err != nil {
		return sessionTokens{}, err
	}
	refresh, err := h.tokens.IssueRefresh(userID)
	if err != nil {
		return sessionTokens{}, err
	}
	return sessionTokens{
		AccessToken:      access.AccessToken,
		TokenType:        access.TokenType,
		ExpiresIn:        access.ExpiresIn,
		RefreshToken:     refresh,
		RefreshExpiresIn: int64(helper.RefreshTokenTTL / time.Second),
	}, nil
}

// Refresh returns a new access token for a valid refresh token that is not on
// the blacklist. The refresh token stays the same until it expires; then the
// user logs in again.
func (h *Controller) Refresh(c *echo.Context) error {
	var input refreshRequest
	if err := decodeAuthBody(c, &input); err != nil {
		return err
	}
	if err := c.Validate(&input); err != nil {
		return validationError(err)
	}

	claims, err := h.tokens.ParseRefresh(input.RefreshToken)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid refresh token")
	}
	revoked, err := h.models.RefreshRevoked(c.Request().Context(), claims.TokenID, claims.UserID, claims.IssuedAt)
	if err != nil {
		return err
	}
	if revoked {
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid refresh token")
	}

	access, err := h.tokens.Issue(claims.UserID)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, response{Status: statusOK, Data: access})
}
