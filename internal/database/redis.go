package database

import "github.com/redis/go-redis/v9"

// OpenRedis initializes a Redis client for the requested logical database.
func OpenRedis(settings *redis.Options, db int) *redis.Client {
	options := *settings
	options.DB = db
	return redis.NewClient(&options)
}
