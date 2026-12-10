package blacklist

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// KeyPrefix starts every blacklist key: refresh_blacklist:<token or user ID>.
const KeyPrefix = "refresh_blacklist:"

// RedisDB is the Redis database that holds the blacklist, whatever database
// REDIS_URL names.
const RedisDB = 0

// redisClient is the part of *redis.Client the checker uses.
type redisClient interface {
	MGet(ctx context.Context, keys ...string) *redis.SliceCmd
	Ping(ctx context.Context) *redis.StatusCmd
}

// Redis reads the blacklist from Redis. A token ID key revokes that token
// whatever its value. A user ID key holds a Unix time in seconds and revokes
// the user's tokens issued before it; any other value revokes all of them.
// Give each key an expiry of 30 days, the refresh token lifetime.
type Redis struct {
	client redisClient
}

// NewRedis returns a checker that reads the blacklist from client.
func NewRedis(client redisClient) *Redis {
	return &Redis{client: client}
}

func (r *Redis) Revoked(ctx context.Context, tokenID, userID string, issuedAt time.Time) (bool, error) {
	values, err := r.client.MGet(ctx, KeyPrefix+tokenID, KeyPrefix+userID).Result()
	if err != nil {
		return false, fmt.Errorf("read refresh token blacklist from Redis: %w", err)
	}
	if values[0] != nil {
		return true, nil
	}
	if values[1] == nil {
		return false, nil
	}
	text, _ := values[1].(string)
	seconds, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return true, nil
	}
	return issuedBefore(issuedAt, time.Unix(seconds, 0)), nil
}

func (r *Redis) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}
