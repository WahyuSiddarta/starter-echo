package model

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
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
	db             *DB
	blacklistRedis *redis.Client
}

// slowStatement is the duration at which a logged statement is reported at
// warning level.
const slowStatement = 200 * time.Millisecond

// New uses the optional Redis client for the blacklist and wraps the shared
// PostgreSQL pool with ant when a pool is configured. The shared
// handle does not track loaded rows; start an ant.Session per request only
// where a handler loads rows, edits them, and saves them with SaveChanges.
//
// A non-nil sqlLogger receives every statement: failures at error level, slow
// ones at warning level, the rest at debug level. Argument values are never
// logged.
func New(pool *sql.DB, sqlLogger *slog.Logger, blacklistRedis *redis.Client) (*Models, error) {
	models := &Models{blacklistRedis: blacklistRedis}
	if pool == nil {
		return models, nil
	}
	var options []ant.Option
	if sqlLogger != nil {
		options = append(options, ant.WithLogger(sqlLogger, ant.SlowThreshold(slowStatement)))
	}
	db, err := ant.Wrap[DB](postgres.Dialect, pool, options...)
	if err != nil {
		return nil, fmt.Errorf("wrap database with ant: %w", err)
	}
	models.db = db
	return models, nil
}

// Ping checks the PostgreSQL connection when configured.
func (m *Models) Ping(ctx context.Context) error {
	if m.db == nil {
		return nil
	}
	return m.db.DB().PingContext(ctx)
}

// PingRedis checks the Redis connection when configured.
func (m *Models) PingRedis(ctx context.Context) error {
	if m.blacklistRedis == nil {
		return nil
	}
	return m.blacklistRedis.Ping(ctx).Err()
}

// UsesRedisBlacklist reports whether the refresh token blacklist is in Redis
// rather than PostgreSQL.
func (m *Models) UsesRedisBlacklist() bool {
	return m.blacklistRedis != nil
}
