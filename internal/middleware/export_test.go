package middleware

import "starter-echo/internal/model"

// Test hooks for package middleware_test.

type IdempotencyStore = idempotencyStore

var ErrLockTaken = model.ErrIdempotencyLockTaken

func NewIdempotencyWithStore(store IdempotencyStore) *Idempotency {
	return &Idempotency{store: store}
}
