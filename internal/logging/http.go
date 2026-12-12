package logging

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"starter-echo/internal/helper"
)

// maxRequestIDLength bounds a client-supplied request ID.
const maxRequestIDLength = 64

// RequestID assigns the request ID and adds request metadata to the context
// logger. Echo keeps any X-Request-ID the client sends, so this middleware
// first drops one that is not a plausible ID: longer than 64 characters or
// with characters outside A-Z, a-z, 0-9, ".", "_", and "-". Echo then
// generates a new one. IDs such as UUIDs, or those a proxy forwards, pass
// through, so requests stay traceable across services.
func RequestID() echo.MiddlewareFunc {
	assign := middleware.RequestIDWithConfig(middleware.RequestIDConfig{
		RequestIDHandler: func(c *echo.Context, requestID string) {
			c.SetLogger(c.Logger().With(
				slog.String("route", c.Path()),
				slog.String("request_id", requestID),
			))
		},
	})
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		handler := assign(next)
		return func(c *echo.Context) error {
			header := c.Request().Header
			if id := header.Get(echo.HeaderXRequestID); id != "" && !validRequestID(id) {
				header.Del(echo.HeaderXRequestID)
			}
			return handler(c)
		}
	}
}

func validRequestID(id string) bool {
	if len(id) > maxRequestIDLength {
		return false
	}
	for i := 0; i < len(id); i++ {
		switch b := id[i]; {
		case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9', b == '.', b == '_', b == '-':
		default:
			return false
		}
	}
	return true
}

// RequestLogger records HTTP requests and logs all server failures at error level.
func RequestLogger() echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		HandleError:      true,
		LogLatency:       true,
		LogRemoteIP:      true,
		LogHost:          true,
		LogMethod:        true,
		LogUserAgent:     true,
		LogStatus:        true,
		LogContentLength: true,
		LogResponseSize:  true,
		LogValuesFunc: func(c *echo.Context, values middleware.RequestLoggerValues) error {
			level := slog.LevelInfo
			message := "REQUEST"
			attrs := []slog.Attr{
				slog.String("method", values.Method),
				// The query keeps its parameters but not sensitive values.
				slog.String("uri", redactURI(c.Request().URL)),
				slog.Int("status", values.Status),
				slog.Duration("latency", values.Latency),
				slog.String("host", values.Host),
				slog.String("bytes_in", values.ContentLength),
				slog.Int64("bytes_out", values.ResponseSize),
				slog.String("user_agent", values.UserAgent),
				slog.String("remote_ip", values.RemoteIP),
			}
			serverFailure := values.Status >= http.StatusInternalServerError
			if values.Error != nil {
				// A client that disconnected is not a server failure.
				if !helper.ClientClosed(c.Request().Context(), values.Error) {
					code := echo.StatusCode(values.Error)
					serverFailure = serverFailure || code < http.StatusBadRequest || code >= http.StatusInternalServerError
				}
				attrs = append(attrs, slog.String("error", values.Error.Error()))
			}
			if serverFailure {
				level = slog.LevelError
				message = "REQUEST_ERROR"
			}
			c.Logger().LogAttrs(c.Request().Context(), level, message, attrs...)
			return nil
		},
	})
}
