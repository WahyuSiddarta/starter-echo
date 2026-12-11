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
