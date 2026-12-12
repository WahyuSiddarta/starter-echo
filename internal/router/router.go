// Package router configures Echo and registers the service's HTTP routes.
package router

import (
	"log/slog"
	"time"

	"github.com/labstack/echo/v5"
	echomiddleware "github.com/labstack/echo/v5/middleware"

	"starter-echo/internal/config"
	"starter-echo/internal/controller"
	"starter-echo/internal/helper"
	"starter-echo/internal/logging"
	"starter-echo/internal/middleware"
)

const (
	// maxRequestBody caps every request body at 5 MiB. Endpoints can set a
	// lower limit of their own, as the auth endpoints do.
	maxRequestBody = 5 << 20
	// requestTimeout cancels a request's context, and the database and Redis
	// calls that use it, before the server's 90-second write timeout. A
	// handler that returns the resulting context error gets HTTP 503.
	requestTimeout = 60 * time.Second
)

// Dependencies are what the router registers routes and middleware with.
type Dependencies struct {
	Logger   *slog.Logger
	Handlers *controller.Controller
	// Tokens enables the auth routes; nil leaves them out.
	Tokens *helper.Tokens
	HTTP   config.HTTP
	// Idempotency is nil when neither Redis nor PostgreSQL is configured.
	Idempotency *middleware.Idempotency
	// RateLimits defaults to a new limiter when nil.
	RateLimits *middleware.RateLimiter
	// PanicAlert queues a Telegram alert for a recovered panic; nil skips it.
	PanicAlert func(string) error
}

// New builds the HTTP router around the shared controller.
func New(deps Dependencies) *echo.Echo {
	if deps.RateLimits == nil {
		deps.RateLimits = middleware.NewRateLimiter()
	}
	e := echo.NewWithConfig(echo.Config{
		Logger:           deps.Logger,
		Validator:        helper.NewRequestValidator(),
		JSONSerializer:   jsonSerializer{},
		HTTPErrorHandler: controller.HandleHTTPError,
		IPExtractor:      ipExtractor(deps.HTTP.ClientIPHeader),
	})
	e.Use(
		logging.RequestID(),
		middleware.Recover(deps.PanicAlert),
		logging.RequestLogger(),
	)
	if deps.HTTP.CORSEnabled() {
		e.Use(corsMiddleware(deps.HTTP))
	}
	e.Use(
		securityHeaders(),
		echomiddleware.BodyLimit(maxRequestBody),
		echomiddleware.ContextTimeout(requestTimeout),
	)
	e.GET("/health", deps.Handlers.Health)
	e.GET("/ready", deps.Handlers.Ready)
	e.GET("/favicon.ico", deps.Handlers.Favicon)
	e.HEAD("/favicon.ico", deps.Handlers.Favicon)
	if deps.Tokens != nil {
		registerAuth(e, deps.Handlers, deps.Tokens, deps.RateLimits)
	}
	// Routes that must run once per Idempotency-Key take
	// idempotency.Require(), after RequireJWT when they have it:
	//   group.POST("/orders", handlers.CreateOrder, idempotency.Require())
	_ = deps.Idempotency
	return e
}
