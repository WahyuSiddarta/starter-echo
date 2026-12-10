package config

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap/zapcore"
)

// Config holds the validated startup settings for the service.
type Config struct {
	Port     int
	Logging  Logging
	HTTP     HTTP
	Telegram Telegram
	Database *pgx.ConnConfig
	// Redis is nil unless REDIS_URL is set.
	Redis  *redis.Options
	JWTKey []byte
	// PasswordPepper is the secret HMAC key applied to passwords before Argon2id.
	PasswordPepper []byte
}

// Logging holds the startup settings for the JSON logger.
type Logging struct {
	Level         zapcore.Level
	SamplePercent int
	// SQL logs every database statement, for local debugging.
	SQL bool
}

// Load reads and validates the service's process environment.
func Load() (Config, error) {
	port, err := strconv.ParseUint(envOrDefault("PORT", "8080"), 10, 16)
	if err != nil || port == 0 {
		return Config{}, errors.New("PORT must be an integer from 1 to 65535")
	}

	levelText := strings.ToLower(envOrDefault("LOG_LEVEL", "info"))
	var level zapcore.Level
	if err := level.UnmarshalText([]byte(levelText)); err != nil || level.String() != levelText || level > zapcore.ErrorLevel {
		return Config{}, errors.New("LOG_LEVEL must be debug, info, warn, or error")
	}

	percent, err := strconv.Atoi(envOrDefault("LOG_SAMPLE_PERCENT", "10"))
	if err != nil || percent < 0 || percent > 100 {
		return Config{}, errors.New("LOG_SAMPLE_PERCENT must be an integer from 0 to 100")
	}

	logSQL, err := parseBool("LOG_SQL", "false")
	if err != nil {
		return Config{}, err
	}
	httpSettings, err := loadHTTP()
	if err != nil {
		return Config{}, err
	}

	telegram, err := loadTelegram()
	if err != nil {
		return Config{}, err
	}

	database, err := loadDatabase()
	if err != nil {
		return Config{}, err
	}
	redisOptions, err := loadRedis()
	if err != nil {
		return Config{}, err
	}
	jwtKey, err := loadJWTKey()
	if err != nil {
		return Config{}, err
	}
	if len(jwtKey) > 0 && database == nil {
		return Config{}, errors.New("DATABASE_URL is required when JWT_SECRET is configured")
	}
	pepper, err := loadPasswordPepper(jwtKey)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Port:           int(port),
		Logging:        Logging{Level: level, SamplePercent: percent, SQL: logSQL},
		HTTP:           httpSettings,
		Telegram:       telegram,
		Database:       database,
		Redis:          redisOptions,
		JWTKey:         jwtKey,
		PasswordPepper: pepper,
	}, nil
}

func envOrDefault(name, fallback string) string {
	value, exists := os.LookupEnv(name)
	if !exists {
		return fallback
	}
	return strings.TrimSpace(value)
}
