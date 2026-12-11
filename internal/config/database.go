package config

import (
	"errors"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
)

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

func loadDatabase(env environment) (*pgx.ConnConfig, error) {
	dsn := env["DATABASE_URL"]
	if dsn == "" {
		return nil, nil
	}
	if !strings.HasPrefix(dsn, "postgres://") && !strings.HasPrefix(dsn, "postgresql://") {
		return nil, errors.New("DATABASE_URL must be a PostgreSQL URL")
	}
	settings, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("DATABASE_URL is invalid")
	}
	return settings, nil
}
