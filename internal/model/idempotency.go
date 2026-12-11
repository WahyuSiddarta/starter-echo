package model

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/skudra-go/ant"
)

const (
	// IdempotencyLockTTL bounds how long a crashed instance blocks a key.
	// It exceeds the server's 90-second write timeout.
	IdempotencyLockTTL = 2 * time.Minute
	// IdempotencyStoreTimeout bounds individual idempotency storage calls.
	IdempotencyStoreTimeout = 2 * time.Second
)

// ErrIdempotencyLockTaken reports that another request holds the key's lock.
var ErrIdempotencyLockTaken = errors.New("idempotency key is locked")

// IdempotencyKey is a row of idempotency_keys: the lock and stored response
// for one idempotency key, used when Redis is not configured.
type IdempotencyKey struct {
	Key         string
	Token       string
	Response    []byte `json:"-"`
	LockedUntil time.Time
	ExpiresAt   time.Time
}

// IdempotencyKeys names the IdempotencyKey columns for ant queries.
var IdempotencyKeys = ant.Fields[IdempotencyKey]()

// Configure maps IdempotencyKey to the idempotency_keys table.
func (IdempotencyKey) Configure(b *ant.ModelBuilder[IdempotencyKey]) {
	b.Table("idempotency_keys")
	b.Key(&IdempotencyKeys.Key).NotGenerated()
	b.Column(&IdempotencyKeys.Response).Sensitive()
	b.NoTimestamps()
}

// The idempotency statements compare times with the database's now(), so
// every instance behind a load balancer uses the same clock. Their text is
// fixed; every value is a bound argument.
const (
	selectIdempotentResponse = `SELECT key, response FROM idempotency_keys
WHERE key = $1 AND response IS NOT NULL AND expires_at > now()`

	// lockIdempotencyKey inserts the row, or takes over one whose lock has
	// expired and that holds no live response. It affects no row while
	// another request holds the lock.
	lockIdempotencyKey = `INSERT INTO idempotency_keys (key, token, locked_until, expires_at)
VALUES ($1, $2, now() + make_interval(secs => $3), now() + make_interval(secs => $3))
ON CONFLICT (key) DO UPDATE SET
	token = excluded.token, response = NULL,
	locked_until = excluded.locked_until, expires_at = excluded.expires_at
WHERE idempotency_keys.locked_until <= now()
	AND (idempotency_keys.response IS NULL OR idempotency_keys.expires_at <= now())`

	unlockIdempotencyKey = `UPDATE idempotency_keys SET locked_until = now()
WHERE key = $1 AND token = $2`

	storeIdempotentResponse = `UPDATE idempotency_keys
SET response = $2, expires_at = now() + make_interval(secs => $3)
WHERE key = $1`

	// deleteExpiredIdempotencyKeys deletes one batch of expired, unlocked
	// rows. PostgreSQL has no TTL, so the app deletes them.
	deleteExpiredIdempotencyKeys = `DELETE FROM idempotency_keys WHERE key IN (
	SELECT key FROM idempotency_keys
	WHERE expires_at <= now() AND locked_until <= now()
	LIMIT 500)`
	expiredIdempotencyBatch = 500
)

// IdempotentResponse returns the stored response for key, or nil when there
// is none or it has expired.
func (m *Models) IdempotentResponse(ctx context.Context, key string) ([]byte, error) {
	row, err := ant.Raw[IdempotencyKey](m.db, selectIdempotentResponse, key).First(ctx)
	if errors.Is(err, ant.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read idempotent response: %w", err)
	}
	return row.Response, nil
}

// LockIdempotencyKey takes the lock on key for ttl, owned by token. It reports
// false when another request holds the lock or the key has a live response.
func (m *Models) LockIdempotencyKey(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	n, err := ant.Raw[any](m.db, lockIdempotencyKey, key, token, ttl.Seconds()).Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("lock idempotency key: %w", err)
	}
	return n > 0, nil
}

// UnlockIdempotencyKey releases the lock on key if token still owns it.
func (m *Models) UnlockIdempotencyKey(ctx context.Context, key, token string) error {
	if _, err := ant.Raw[any](m.db, unlockIdempotencyKey, key, token).Exec(ctx); err != nil {
		return fmt.Errorf("unlock idempotency key: %w", err)
	}
	return nil
}

// StoreIdempotentResponse stores the response for a locked key for ttl.
func (m *Models) StoreIdempotentResponse(ctx context.Context, key string, response []byte, ttl time.Duration) error {
	if _, err := ant.Raw[any](m.db, storeIdempotentResponse, key, response, ttl.Seconds()).Exec(ctx); err != nil {
		return fmt.Errorf("store idempotent response: %w", err)
	}
	return nil
}

// DeleteExpiredIdempotencyKeys deletes expired, unlocked rows in batches, so
// no statement holds many row locks.
func (m *Models) DeleteExpiredIdempotencyKeys(ctx context.Context) error {
	for {
		n, err := ant.Raw[any](m.db, deleteExpiredIdempotencyKeys).Exec(ctx)
		if err != nil {
			return fmt.Errorf("delete expired idempotency keys: %w", err)
		}
		if n < expiredIdempotencyBatch {
			return nil
		}
	}
}
