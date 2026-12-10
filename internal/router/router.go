// Package router configures Echo and registers the service's HTTP routes.
package router

import (
	"log/slog"

	"github.com/labstack/echo/v5"
	echomiddleware "github.com/labstack/echo/v5/middleware"

	"starter-echo/internal/controller"
	"starter-echo/internal/helper"
	"starter-echo/internal/logging"
	"starter-echo/internal/middleware"
)

// maxRequestBody caps every request body at 5 MiB. Endpoints can set a lower
// limit of their own, as the auth endpoints do.
const maxRequestBody = 5 << 20

// New builds the HTTP router around the shared controller.
func New(logger *slog.Logger, enqueuePanicAlert func(string) error, handlers *controller.Controller, tokens *helper.Tokens) *echo.Echo {
	e := echo.NewWithConfig(echo.Config{
		Logger:           logger,
		Validator:        helper.NewRequestValidator(),
		JSONSerializer:   jsonSerializer{},
		HTTPErrorHandler: controller.HandleHTTPError,
	})
	e.Use(
		logging.RequestID(),
		middleware.Recover(enqueuePanicAlert),
		logging.RequestLogger(),
		echomiddleware.BodyLimit(maxRequestBody),
	)
	e.GET("/health", handlers.Health)
	e.GET("/favicon.ico", handlers.Favicon)
	e.HEAD("/favicon.ico", handlers.Favicon)
	if tokens != nil {
		registerAuth(e, handlers, tokens)
	}
	return e
}
