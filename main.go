package main

import (
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"

	"starter-echo/internal/background"
	"starter-echo/internal/config"
	"starter-echo/internal/controller"
	"starter-echo/internal/database"
	"starter-echo/internal/helper"
	"starter-echo/internal/logging"
	"starter-echo/internal/model"
	"starter-echo/internal/router"
	"starter-echo/internal/telegram"
)

func main() {
	os.Exit(run())
}

func run() int {
	settings, err := config.Load()
	if err != nil {
		logging.New(config.Logging{}).Error("Invalid application configuration", zap.Error(err))
		return 1
	}

	logger := logging.New(settings.Logging)
	var models *model.Models
	if settings.Database != nil {
		db := database.Open(settings.Database)
		defer db.Close()
		var sqlLogger *slog.Logger
		if settings.Logging.SQL {
			sqlLogger = logging.NewSQL()
		}
		models, err = model.New(db, sqlLogger)
		if err != nil {
			logger.Error("Failed to initialize database models", zap.Error(err))
			return 1
		}
	}

	echoLogger := slog.New(zapslog.NewHandler(logger.Core()))
	jobs := background.New(logger)
	telegramPool, err := telegram.NewPool(settings.Telegram, jobs, logger)
	if err != nil {
		logger.Error("Failed to start Telegram worker pool", zap.Error(err))
		return 1
	}
	var tokens *helper.Tokens
	if len(settings.JWTKey) > 0 {
		tokens = helper.NewTokens(settings.JWTKey)
	}
	handlers := controller.New(models, tokens, settings.PasswordPepper)
	server := &http.Server{
		Addr:              ":" + strconv.Itoa(settings.Port),
		Handler:           router.New(echoLogger, telegramPool.Enqueue, handlers, tokens),
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(echoLogger.Handler(), slog.LevelError),
	}

	if err := runHTTPServer(server, jobs, telegramPool, logger); err != nil {
		logger.Error("Application stopped with an error", zap.Error(err))
		return 1
	}
	return 0
}
