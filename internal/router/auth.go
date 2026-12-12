package router

import (
	"time"

	"github.com/labstack/echo/v5"

	"starter-echo/internal/controller"
	"starter-echo/internal/helper"
	"starter-echo/internal/middleware"
)

// Per-IP limits on the public auth routes. Login also has a per-email limit
// in the controller.
var (
	registerRate = middleware.Rate{Requests: 5, Per: time.Minute, Burst: 3}
	loginRate    = middleware.Rate{Requests: 10, Per: time.Minute, Burst: 5}
	refreshRate  = middleware.Rate{Requests: 30, Per: time.Minute, Burst: 10}
	logoutRate   = middleware.Rate{Requests: 30, Per: time.Minute, Burst: 10}
)

func registerAuth(e *echo.Echo, handlers *controller.Controller, tokens *helper.Tokens, limits *middleware.RateLimiter) {
	group := e.Group("/auth")
	group.POST("/register", handlers.Register, limits.PerIP("auth.register", registerRate))
	group.POST("/login", handlers.Login, limits.PerIP("auth.login", loginRate))
	group.POST("/refresh", handlers.Refresh, limits.PerIP("auth.refresh", refreshRate))
	group.POST("/logout", handlers.Logout, limits.PerIP("auth.logout", logoutRate))
	group.GET("/me", handlers.Me, middleware.RequireJWT(tokens))
}
