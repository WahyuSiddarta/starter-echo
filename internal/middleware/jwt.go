package middleware

import (
	"strings"

	"github.com/labstack/echo/v5"

	"starter-echo/internal/helper"
)

const subjectKey = "auth.subject"

// RequireJWT verifies a Bearer access token before calling the handler.
func RequireJWT(tokens *helper.Tokens) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			scheme, value, _ := strings.Cut(c.Request().Header.Get("Authorization"), " ")
			if strings.EqualFold(scheme, "Bearer") {
				subject, err := tokens.Subject(strings.TrimSpace(value))
				if err == nil {
					c.Set(subjectKey, subject)
					return next(c)
				}
			}
			c.Response().Header().Set("WWW-Authenticate", "Bearer")
			return echo.ErrUnauthorized
		}
	}
}

// AuthSubject returns the verified JWT subject for this request.
func AuthSubject(c *echo.Context) string {
	subject, _ := c.Get(subjectKey).(string)
	return subject
}
