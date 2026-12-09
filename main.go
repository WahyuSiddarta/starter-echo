package main

import (
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"

	"starter-echo/internal/config"
	"starter-echo/internal/controller"
	"starter-echo/internal/helper"
	"starter-echo/internal/logging"
)

func main() {
	settings, err := config.Load()
	if err != nil {
		logging.New(config.Logging{}).Error("Invalid application configuration", zap.Error(err))
		os.Exit(1)
	}

	logger := logging.New(settings.Logging)
	echoLogger := slog.New(zapslog.NewHandler(logger.Core()))
	router := echo.NewWithConfig(echo.Config{
		Logger:           echoLogger,
		Validator:        helper.NewRequestValidator(),
		HTTPErrorHandler: controller.HandleHTTPError,
	})
	router.Use(logging.RequestID(), logging.RequestLogger(), middleware.Recover())
	router.GET("/health", controller.Health)

	server := &http.Server{
		Addr:              ":" + strconv.Itoa(settings.Port),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(echoLogger.Handler(), slog.LevelError),
	}

	logger.Info("HTTP server listening", zap.String("addr", server.Addr))
	if err := server.ListenAndServe(); err != nil {
		logger.Error("HTTP server stopped", zap.Error(err))
		os.Exit(1)
	}
}
