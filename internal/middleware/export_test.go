package middleware

// Test hooks for package middleware_test.

type IdempotencyStore = idempotencyStore

var ErrLockTaken = errLockTaken

func NewIdempotencyWithStore(store IdempotencyStore) *Idempotency {
	return &Idempotency{store: store}
}
