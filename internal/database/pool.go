package database

import (
	"database/sql"
	"runtime"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Open initializes the shared database/sql pool with the pgx PostgreSQL driver.
func Open(settings *pgx.ConnConfig) *sql.DB {
	db := stdlib.OpenDB(*settings)
	maxConns := max(4, runtime.NumCPU())
	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(maxConns)
	db.SetConnMaxLifetime(time.Hour)
	db.SetConnMaxIdleTime(30 * time.Minute)
	return db
}
