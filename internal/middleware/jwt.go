package middleware

import (
	"strings"

	"github.com/labstack/echo/v5"

	"starter-echo/internal/helper"
)

const userIDKey = "auth.user_id"

// RequireJWT verifies a Bearer access token before calling the handler.
func RequireJWT(tokens *helper.Tokens) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			scheme, value, _ := strings.Cut(c.Request().Header.Get("Authorization"), " ")
			if strings.EqualFold(scheme, "Bearer") {
				userID, err := tokens.Subject(strings.TrimSpace(value))
				if err == nil {
					c.Set(userIDKey, userID)
					return next(c)
				}
			}
			c.Response().Header().Set("WWW-Authenticate", "Bearer")
			return echo.ErrUnauthorized
		}
	}
}

// UserID returns the UUIDv7 identity set by RequireJWT.
// It must be called only on routes guarded by RequireJWT.
func UserID(c *echo.Context) string {
	return c.Get(userIDKey).(string)
}
