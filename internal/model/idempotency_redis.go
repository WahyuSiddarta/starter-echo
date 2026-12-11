package model

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis/goredis/v9"
	"github.com/redis/go-redis/v9"
)

// IdempotencyRedisDB holds the idempotency locks and stored responses.
const IdempotencyRedisDB = 1

// NewRedisIdempotencyStore uses the client on IdempotencyRedisDB.
func NewRedisIdempotencyStore(client *redis.Client) *RedisIdempotencyStore {
	return &RedisIdempotencyStore{client: client, locks: redsync.New(goredis.NewPool(client))}
}

// RedisIdempotencyStore shares idempotency locks and responses across instances.
type RedisIdempotencyStore struct {
	client *redis.Client
	locks  *redsync.Redsync
}

func (s *RedisIdempotencyStore) Get(ctx context.Context, key string) ([]byte, error) {
	value, err := s.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read idempotent response: %w", err)
	}
	return value, nil
}

func (s *RedisIdempotencyStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return s.client.Set(ctx, key, value, ttl).Err()
}

func (s *RedisIdempotencyStore) Lock(ctx context.Context, key string) (func(context.Context), error) {
	mutex := s.locks.NewMutex(key, redsync.WithExpiry(IdempotencyLockTTL), redsync.WithTries(1))
	lockCtx, cancel := context.WithTimeout(ctx, IdempotencyStoreTimeout)
	defer cancel()
	if err := mutex.TryLockContext(lockCtx); err != nil {
		var taken *redsync.ErrTaken
		var nodeTaken *redsync.ErrNodeTaken
		if errors.As(err, &taken) || errors.As(err, &nodeTaken) || errors.Is(err, redsync.ErrFailed) {
			return nil, ErrIdempotencyLockTaken
		}
		return nil, fmt.Errorf("lock idempotency key: %w", err)
	}
	return func(ctx context.Context) {
		unlockCtx, cancel := context.WithTimeout(ctx, IdempotencyStoreTimeout)
		defer cancel()
		// An expired lock needs no release; the stored response, not the
		// lock, decides what repeats receive.
		_, _ = mutex.UnlockContext(unlockCtx)
	}, nil
}
