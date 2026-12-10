// Package blacklist checks refresh tokens against the refresh token blacklist,
// which is maintained by hand. The app only reads it: from Redis when
// REDIS_URL is set, otherwise from PostgreSQL's refresh_token_blacklist table.
//
// An entry names either a refresh token's ID, which revokes that login, or a
// user ID, which revokes the user's refresh tokens issued before its cutoff.
package blacklist

import (
	"context"
	"time"
)

// Checker reports whether a refresh token is revoked.
type Checker interface {
	// Revoked reports whether the token with tokenID, issued to userID at
	// issuedAt, is on the blacklist.
	Revoked(ctx context.Context, tokenID, userID string, issuedAt time.Time) (bool, error)
	// Ping checks that the blacklist store is reachable.
	Ping(ctx context.Context) error
}

// issuedBefore reports whether a token issued at issuedAt falls under a
// user's cutoff. Token times have whole seconds, so a login in the same second
// as the cutoff counts as after it.
func issuedBefore(issuedAt, cutoff time.Time) bool {
	return issuedAt.Before(cutoff.Truncate(time.Second))
}
