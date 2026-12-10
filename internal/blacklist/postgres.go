package blacklist

import (
	"context"
	"time"

	"starter-echo/internal/model"
)

// Postgres reads the blacklist from the refresh_token_blacklist table.
type Postgres struct {
	models *model.Models
}

// NewPostgres returns a checker that reads the blacklist through models.
func NewPostgres(models *model.Models) *Postgres {
	return &Postgres{models: models}
}

func (p *Postgres) Revoked(ctx context.Context, tokenID, userID string, issuedAt time.Time) (bool, error) {
	entries, err := p.models.BlacklistEntries(ctx, tokenID, userID)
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

func (p *Postgres) Ping(ctx context.Context) error {
	return p.models.Ping(ctx)
}
