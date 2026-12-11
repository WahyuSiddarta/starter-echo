package config

import (
	"errors"
	"strings"

	"github.com/redis/go-redis/v9"
)

// loadRedis reads REDIS_URL, such as redis://user:password@localhost:6379/0 or
// rediss:// for TLS. Unset means the app does not use Redis.
func loadRedis(env environment) (*redis.Options, error) {
	url := env.orDefault("REDIS_URL", "")
	if url == "" {
		return nil, nil
	}
	if !strings.HasPrefix(url, "redis://") && !strings.HasPrefix(url, "rediss://") {
		return nil, errors.New("REDIS_URL must be a redis:// or rediss:// URL")
	}
	options, err := redis.ParseURL(url)
	if err != nil {
		return nil, errors.New("REDIS_URL is invalid")
	}
	return options, nil
}
