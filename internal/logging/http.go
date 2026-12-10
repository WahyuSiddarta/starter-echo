package logging

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"starter-echo/internal/helper"
)

// RequestID assigns the request ID and adds request metadata to the context logger.
func RequestID() echo.MiddlewareFunc {
	return middleware.RequestIDWithConfig(middleware.RequestIDConfig{
		RequestIDHandler: func(c *echo.Context, requestID string) {
			c.SetLogger(c.Logger().With(
				slog.String("route", c.Path()),
				slog.String("request_id", requestID),
			))
		},
	})
}

// RequestLogger records HTTP requests and logs all server failures at error level.
func RequestLogger() echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		HandleError:      true,
		LogLatency:       true,
		LogRemoteIP:      true,
		LogHost:          true,
		LogMethod:        true,
		LogURI:           true,
		LogUserAgent:     true,
		LogStatus:        true,
		LogContentLength: true,
		LogResponseSize:  true,
		LogValuesFunc: func(c *echo.Context, values middleware.RequestLoggerValues) error {
			level := slog.LevelInfo
			message := "REQUEST"
			attrs := []slog.Attr{
				slog.String("method", values.Method),
				slog.String("uri", values.URI),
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
