package config

import (
	"errors"
	"strconv"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
)

// Database holds the PostgreSQL connection settings.
type Database struct {
	Conn *pgx.ConnConfig
	// MaxConns caps the pool's open connections, from DB_MAX_CONNS. It has no
	// default: size it from the database's max_connections divided by the
	// number of instances that share it.
	MaxConns int
}

// Migration holds the startup settings for the standalone migration command.
type Migration struct {
	DatabaseURL string
}

var loadMigrationOnce = sync.OnceValue(func() Migration {
	return Migration{DatabaseURL: readEnvironment()["DATABASE_URL"]}
})

// LoadMigration returns the migration settings captured on its first call.
func LoadMigration() Migration {
	return loadMigrationOnce()
}

func loadDatabase(env environment) (*Database, error) {
	dsn := env["DATABASE_URL"]
	if dsn == "" {
		return nil, nil
	}
	if !strings.HasPrefix(dsn, "postgres://") && !strings.HasPrefix(dsn, "postgresql://") {
		return nil, errors.New("DATABASE_URL must be a PostgreSQL URL")
	}
	conn, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("DATABASE_URL is invalid")
	}
	maxConns, err := strconv.ParseUint(env["DB_MAX_CONNS"], 10, 16)
	if err != nil || maxConns == 0 {
		return nil, errors.New("DB_MAX_CONNS is required with DATABASE_URL and must be an integer from 1 to 65535")
	}
	return &Database{Conn: conn, MaxConns: int(maxConns)}, nil
}
