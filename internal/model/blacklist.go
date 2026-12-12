package model

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/skudra-go/ant"
)

// BlacklistEntry is a row of refresh_token_blacklist, which is maintained by
// hand. ID is a refresh token's ID, revoking that login, or a user ID,
// revoking that user's refresh tokens issued before RevokedBefore.
type BlacklistEntry struct {
	ID            string
	RevokedBefore time.Time
}

// Blacklist names the BlacklistEntry columns for ant queries.
var Blacklist = ant.Fields[BlacklistEntry]()

// Configure maps BlacklistEntry to the refresh_token_blacklist table.
func (BlacklistEntry) Configure(b *ant.ModelBuilder[BlacklistEntry]) {
	b.Table("refresh_token_blacklist")
	b.Key(&Blacklist.ID).NotGenerated()
	b.NoTimestamps()
}

// BlacklistEntries returns the blacklist rows for the given IDs.
func (m *Models) BlacklistEntries(ctx context.Context, ids ...string) ([]BlacklistEntry, error) {
	rows, err := m.db.RefreshBlacklist.Where(ant.In(&Blacklist.ID, ids...)).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("read refresh token blacklist: %w", err)
	}
	entries := make([]BlacklistEntry, len(rows))
	for i, row := range rows {
		entries[i] = *row
	}
	return entries, nil
}

const (
	// BlacklistRedisDB is the Redis database that holds the refresh token
	// blacklist, whatever database REDIS_URL names.
	BlacklistRedisDB = 0
	// blacklistKeyPrefix starts every Redis blacklist key:
	// refresh_blacklist:<token or user ID>.
	blacklistKeyPrefix = "refresh_blacklist:"
)

// RefreshRevoked reports whether a refresh token is on the hand-maintained
// blacklist: in Redis when REDIS_URL is set, and in PostgreSQL otherwise. It
// never falls back from one to the other.
//
// An entry names either the token's ID, which revokes that login, or the
// user's ID, which revokes the user's tokens issued before a cutoff.
func (m *Models) RefreshRevoked(ctx context.Context, tokenID, userID string, issuedAt time.Time) (bool, error) {
	if m.blacklistRedis != nil {
		values, err := m.blacklistRedis.MGet(ctx, blacklistKeyPrefix+tokenID, blacklistKeyPrefix+userID).Result()
		if err != nil {
			return false, fmt.Errorf("read refresh token blacklist from Redis: %w", err)
		}
		return revokedInRedis(values[0], values[1], issuedAt), nil
	}
	entries, err := m.BlacklistEntries(ctx, tokenID, userID)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.ID == tokenID || issuedBefore(issuedAt, entry.RevokedBefore) {
			return true, nil
		}
	}
	return false, nil
}

// revokedInRedis reads the Redis values of a token's two keys. A token ID key
// revokes the token whatever its value. A user ID key holds a Unix time in
// seconds and revokes tokens issued before it; any other value revokes all of
// the user's tokens. Missing keys are nil.
func revokedInRedis(tokenEntry, userEntry any, issuedAt time.Time) bool {
	if tokenEntry != nil {
		return true
	}
	if userEntry == nil {
		return false
	}
	text, _ := userEntry.(string)
	seconds, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return true
	}
	return issuedBefore(issuedAt, time.Unix(seconds, 0))
}

// issuedBefore reports whether a token issued at issuedAt falls under a
// user's cutoff. Token times have whole seconds, so a login in the same second
// as the cutoff counts as after it.
func issuedBefore(issuedAt, cutoff time.Time) bool {
	return issuedAt.Before(cutoff.Truncate(time.Second))
}

const (
	// revokeRefreshToken records a logout. A token ID already listed stays
	// as it is, so logging out twice is harmless.
	revokeRefreshToken = `INSERT INTO refresh_token_blacklist (id, note) VALUES ($1, 'logout')
ON CONFLICT (id) DO NOTHING`

	// deleteExpiredBlacklistEntries deletes one batch of rows older than
	// the refresh token lifetime ($1, in seconds), which revoke nothing that
	// has not already expired.
	deleteExpiredBlacklistEntries = `DELETE FROM refresh_token_blacklist WHERE id IN (
	SELECT id FROM refresh_token_blacklist
	WHERE revoked_before < now() - make_interval(secs => $1)
	LIMIT 500)`
	expiredBlacklistBatch = 500
)

// RevokeRefreshToken adds a refresh token's ID to the blacklist until the
// token expires: in Redis when REDIS_URL is set, with a TTL, and in
// PostgreSQL otherwise, where DeleteExpiredBlacklistEntries removes it.
func (m *Models) RevokeRefreshToken(ctx context.Context, tokenID string, expiresAt time.Time) error {
	if m.blacklistRedis != nil {
		// The margin covers the clock skew that token checks allow.
		ttl := time.Until(expiresAt) + time.Minute
		if err := m.blacklistRedis.Set(ctx, blacklistKeyPrefix+tokenID, "logout", ttl).Err(); err != nil {
			return fmt.Errorf("revoke refresh token in Redis: %w", err)
		}
		return nil
	}
	if _, err := ant.Raw[any](m.db, revokeRefreshToken, tokenID).Exec(ctx); err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

// DeleteExpiredBlacklistEntries deletes PostgreSQL blacklist rows older than
// lifetime, in batches so no statement holds many row locks. A row's
// revoked_before is at or after the issue time of every token it revokes,
// so after lifetime those tokens have all expired.
func (m *Models) DeleteExpiredBlacklistEntries(ctx context.Context, lifetime time.Duration) error {
	for {
		n, err := ant.Raw[any](m.db, deleteExpiredBlacklistEntries, lifetime.Seconds()).Exec(ctx)
		if err != nil {
			return fmt.Errorf("delete expired blacklist entries: %w", err)
		}
		if n < expiredBlacklistBatch {
			return nil
		}
	}
}
