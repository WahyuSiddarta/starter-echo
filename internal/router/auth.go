package router

import (
	"github.com/labstack/echo/v5"

	"starter-echo/internal/controller"
	"starter-echo/internal/helper"
	"starter-echo/internal/middleware"
)

// RegisterAuth mounts account endpoints when authentication is configured.
func RegisterAuth(e *echo.Echo, users controller.UserStore, tokens *helper.Tokens) {
	handler := controller.NewAuth(users, tokens)
	group := e.Group("/auth")
	registerRate, registerBurst := middleware.Limit(5), 3
	loginRate, loginBurst := middleware.Limit(10), 5
	group.POST("/register", handler.Register, middleware.GlobalRateLimiter(&registerRate, &registerBurst))
	group.POST("/login", handler.Login, middleware.GlobalRateLimiter(&loginRate, &loginBurst))
	group.GET("/me", handler.Me, middleware.RequireJWT(tokens))
}
