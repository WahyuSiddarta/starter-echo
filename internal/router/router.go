// Package router configures Echo and registers the service's HTTP routes.
package router

import (
	"log/slog"

	"github.com/labstack/echo/v5"

	"starter-echo/internal/controller"
	"starter-echo/internal/helper"
	"starter-echo/internal/logging"
	"starter-echo/internal/middleware"
)

// New builds the HTTP router with the shared logger and optional panic notifier.
func New(logger *slog.Logger, enqueuePanicAlert func(string) error) *echo.Echo {
	e := echo.NewWithConfig(echo.Config{
		Logger:           logger,
		Validator:        helper.NewRequestValidator(),
		JSONSerializer:   jsonSerializer{},
		HTTPErrorHandler: controller.HandleHTTPError,
	})
	e.Use(logging.RequestID(), middleware.Recover(enqueuePanicAlert), logging.RequestLogger())
	e.GET("/health", controller.Health)
	e.GET("/favicon.ico", controller.Favicon)
	e.HEAD("/favicon.ico", controller.Favicon)
	return e
}
