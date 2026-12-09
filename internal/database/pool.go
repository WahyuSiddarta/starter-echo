package database

import (
	"runtime"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

// Open initializes the shared sqlx pool with the pgx PostgreSQL driver.
func Open(settings *pgx.ConnConfig) *sqlx.DB {
	db := sqlx.NewDb(stdlib.OpenDB(*settings), "pgx")
	maxConns := max(4, runtime.NumCPU())
	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(maxConns)
	db.SetConnMaxLifetime(time.Hour)
	db.SetConnMaxIdleTime(30 * time.Minute)
	return db
}
