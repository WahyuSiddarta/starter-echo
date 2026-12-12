package database

import (
	"database/sql"
	"time"

	"github.com/jackc/pgx/v5/stdlib"

	"starter-echo/internal/config"
)

// Open initializes the shared database/sql pool with the pgx PostgreSQL
// driver, capped at the configured DB_MAX_CONNS.
func Open(settings *config.Database) *sql.DB {
	db := stdlib.OpenDB(*settings.Conn)
	db.SetMaxOpenConns(settings.MaxConns)
	db.SetMaxIdleConns(settings.MaxConns)
	db.SetConnMaxLifetime(time.Hour)
	db.SetConnMaxIdleTime(30 * time.Minute)
	return db
}
