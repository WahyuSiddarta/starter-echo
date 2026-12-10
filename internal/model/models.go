package model

import (
	"database/sql"
	"fmt"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
)

// DB lists the application's tables for ant.
type DB struct {
	ant.Context
	Users ant.Table[User]
}

// Models provides database access to the application's models.
type Models struct {
	db *DB
}

// New wraps the shared PostgreSQL pool with ant for all models. The shared
// handle does not track loaded rows; start an ant.Session per request only
// where a handler loads rows, edits them, and saves them with SaveChanges.
func New(pool *sql.DB) (*Models, error) {
	db, err := ant.Wrap[DB](postgres.Dialect, pool)
	if err != nil {
		return nil, fmt.Errorf("wrap database with ant: %w", err)
	}
	return &Models{db: db}, nil
}
