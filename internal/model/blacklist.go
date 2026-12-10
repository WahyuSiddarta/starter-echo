package model

import (
	"context"
	"fmt"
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
