package config

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

func loadDatabase() (*pgx.ConnConfig, error) {
	dsn := envOrDefault("DATABASE_URL", "")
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
