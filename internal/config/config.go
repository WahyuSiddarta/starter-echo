package config

import (
	"errors"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap/zapcore"
)

// Config holds the validated startup settings for the service.
type Config struct {
	Port     int
	Logging  Logging
	HTTP     HTTP
	Telegram Telegram
	Shutdown Shutdown
	// Database is nil unless DATABASE_URL is set.
	Database *Database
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

var loadOnce = sync.OnceValues(func() (Config, error) {
	return load(readEnvironment())
})

// Load returns the service's validated startup settings. The first call loads
// them from the environment. Treat the returned settings as read-only.
func Load() (Config, error) {
	return loadOnce()
}

func load(env environment) (Config, error) {
	port, err := strconv.ParseUint(env.orDefault("PORT", "8080"), 10, 16)
	if err != nil || port == 0 {
		return Config{}, errors.New("PORT must be an integer from 1 to 65535")
	}

	levelText := strings.ToLower(env.orDefault("LOG_LEVEL", "info"))
	var level zapcore.Level
	if err := level.UnmarshalText([]byte(levelText)); err != nil || level.String() != levelText || level > zapcore.ErrorLevel {
		return Config{}, errors.New("LOG_LEVEL must be debug, info, warn, or error")
	}

	percent, err := strconv.Atoi(env.orDefault("LOG_SAMPLE_PERCENT", "10"))
	if err != nil || percent < 0 || percent > 100 {
		return Config{}, errors.New("LOG_SAMPLE_PERCENT must be an integer from 0 to 100")
	}

	logSQL, err := env.parseBool("LOG_SQL", "false")
	if err != nil {
		return Config{}, err
	}
	httpSettings, err := loadHTTP(env)
	if err != nil {
		return Config{}, err
	}

	telegram, err := loadTelegram(env)
	if err != nil {
		return Config{}, err
	}

	shutdown, err := loadShutdown(env)
	if err != nil {
		return Config{}, err
	}

	database, err := loadDatabase(env)
	if err != nil {
		return Config{}, err
	}
	redisOptions, err := loadRedis(env)
	if err != nil {
		return Config{}, err
	}
	jwtKey, err := loadJWTKey(env)
	if err != nil {
		return Config{}, err
	}
	if len(jwtKey) > 0 && database == nil {
		return Config{}, errors.New("DATABASE_URL is required when JWT_SECRET is configured")
	}
	pepper, err := loadPasswordPepper(env, jwtKey)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Port:           int(port),
		Logging:        Logging{Level: level, SamplePercent: percent, SQL: logSQL},
		HTTP:           httpSettings,
		Telegram:       telegram,
		Shutdown:       shutdown,
		Database:       database,
		Redis:          redisOptions,
		JWTKey:         jwtKey,
		PasswordPepper: pepper,
	}, nil
}

type environment map[string]string

func readEnvironment() environment {
	entries := os.Environ()
	env := make(environment, len(entries))
	for _, entry := range entries {
		name, value, ok := strings.Cut(entry, "=")
		if ok {
			// Windows environment keys are case-insensitive.
			if runtime.GOOS == "windows" {
				name = strings.ToUpper(name)
			}
			env[name] = strings.TrimSpace(value)
		}
	}
	return env
}

func (env environment) orDefault(name, fallback string) string {
	value, exists := env[name]
	if !exists {
		return fallback
	}
	return value
}
