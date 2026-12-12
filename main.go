package main

import (
	"database/sql"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"

	"starter-echo/internal/background"
	"starter-echo/internal/config"
	"starter-echo/internal/controller"
	"starter-echo/internal/database"
	"starter-echo/internal/helper"
	"starter-echo/internal/logging"
	"starter-echo/internal/middleware"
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
	var db *sql.DB
	if settings.Database != nil {
		db = database.Open(settings.Database)
		defer db.Close()
	}
	var sqlLogger *slog.Logger
	if db != nil && settings.Logging.SQL {
		sqlLogger = logging.NewSQL()
	}
	var blacklistRedis *redis.Client
	if settings.Redis != nil {
		blacklistRedis = database.OpenRedis(settings.Redis, model.BlacklistRedisDB)
		defer blacklistRedis.Close()
	}
	models, err := model.New(db, sqlLogger, blacklistRedis)
	if err != nil {
		logger.Error("Failed to initialize database models", zap.Error(err))
		return 1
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
	// Idempotency locks and responses live in Redis database 1 when REDIS_URL
	// is set, and in PostgreSQL otherwise; both are shared by every instance.
	var idempotency *middleware.Idempotency
	switch {
	case settings.Redis != nil:
		idempotencyClient := database.OpenRedis(settings.Redis, model.IdempotencyRedisDB)
		defer idempotencyClient.Close()
		idempotency = middleware.NewIdempotency(model.NewRedisIdempotencyStore(idempotencyClient))
	case db != nil:
		idempotency = middleware.NewIdempotencyPostgres(models, jobs)
	}
	// Rate limits are kept in this process's memory, per instance.
	rateLimits := middleware.NewRateLimiter()
	handlers := controller.New(controller.Dependencies{
		Models:     models,
		Tokens:     tokens,
		Pepper:     settings.PasswordPepper,
		RateLimits: rateLimits,
		Jobs:       jobs,
	})
	server := &http.Server{
		Addr: ":" + strconv.Itoa(settings.Port),
		Handler: router.New(router.Dependencies{
			Logger:      echoLogger,
			Handlers:    handlers,
			Tokens:      tokens,
			HTTP:        settings.HTTP,
			Idempotency: idempotency,
			RateLimits:  rateLimits,
			PanicAlert:  telegramPool.Enqueue,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		// A request has 90 seconds to send its body and 90 seconds, from the end
		// of its headers, to receive its response. A kept-alive connection closes
		// after 90 idle seconds.
		ReadTimeout:  90 * time.Second,
		WriteTimeout: 90 * time.Second,
		IdleTimeout:  90 * time.Second,
		ErrorLog:     slog.NewLogLogger(echoLogger.Handler(), slog.LevelError),
	}

	if err := runHTTPServer(server, jobs, telegramPool, handlers.Drain, settings.Shutdown, logger); err != nil {
		logger.Error("Application stopped with an error", zap.Error(err))
		return 1
	}
	return 0
}
