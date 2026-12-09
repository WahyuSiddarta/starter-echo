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
	"starter-echo/internal/logging"
	"starter-echo/internal/router"
	"starter-echo/internal/telegram"
)

func main() {
	settings, err := config.Load()
	if err != nil {
		logging.New(config.Logging{}).Error("Invalid application configuration", zap.Error(err))
		os.Exit(1)
	}

	logger := logging.New(settings.Logging)
	jobs := background.New(logger)
	var telegramPool *telegram.Pool
	var enqueuePanicAlert func(string) error
	if settings.Telegram.BotToken != "" {
		telegramPool, err = telegram.NewPool(settings.Telegram, jobs, logger)
		if err != nil {
			logger.Error("Failed to start Telegram worker pool", zap.Error(err))
			os.Exit(1)
		}
		enqueuePanicAlert = telegramPool.Enqueue
	}

	echoLogger := slog.New(zapslog.NewHandler(logger.Core()))
	server := &http.Server{
		Addr:              ":" + strconv.Itoa(settings.Port),
		Handler:           router.New(echoLogger, enqueuePanicAlert),
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(echoLogger.Handler(), slog.LevelError),
	}

	if err := runHTTPServer(server, jobs, telegramPool, logger); err != nil {
		logger.Error("Application stopped with an error", zap.Error(err))
		os.Exit(1)
	}
}
