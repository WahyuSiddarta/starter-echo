package model

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
)

// DB lists the application's tables for ant.
type DB struct {
	ant.Context
	Users            ant.Table[User]
	RefreshBlacklist ant.Table[BlacklistEntry]
	IdempotencyKeys  ant.Table[IdempotencyKey]
}

// Models provides database access to the application's models.
type Models struct {
	db *DB
}

// slowStatement is the duration at which a logged statement is reported at
// warning level.
const slowStatement = 200 * time.Millisecond

// New wraps the shared PostgreSQL pool with ant for all models. The shared
// handle does not track loaded rows; start an ant.Session per request only
// where a handler loads rows, edits them, and saves them with SaveChanges.
//
// A non-nil sqlLogger receives every statement: failures at error level, slow
// ones at warning level, the rest at debug level. Argument values are never
// logged.
func New(pool *sql.DB, sqlLogger *slog.Logger) (*Models, error) {
	var options []ant.Option
	if sqlLogger != nil {
		options = append(options, ant.WithLogger(sqlLogger, ant.SlowThreshold(slowStatement)))
	}
	db, err := ant.Wrap[DB](postgres.Dialect, pool, options...)
	if err != nil {
		return nil, fmt.Errorf("wrap database with ant: %w", err)
	}
	return &Models{db: db}, nil
}

// Ping checks that the database accepts connections.
func (m *Models) Ping(ctx context.Context) error {
	return m.db.DB().PingContext(ctx)
}
