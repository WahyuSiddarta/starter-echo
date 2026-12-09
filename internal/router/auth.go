package router

import (
	"github.com/labstack/echo/v5"

	"starter-echo/internal/controller"
	"starter-echo/internal/helper"
	"starter-echo/internal/middleware"
)

func registerAuth(e *echo.Echo, handlers *controller.Controller, tokens *helper.Tokens) {
	group := e.Group("/auth")
	registerRate, registerBurst := middleware.Limit(5), 3
	loginRate, loginBurst := middleware.Limit(10), 5
	group.POST("/register", handlers.Register, middleware.GlobalRateLimiter(&registerRate, &registerBurst))
	group.POST("/login", handlers.Login, middleware.GlobalRateLimiter(&loginRate, &loginBurst))
	group.GET("/me", handlers.Me, middleware.RequireJWT(tokens))
}
