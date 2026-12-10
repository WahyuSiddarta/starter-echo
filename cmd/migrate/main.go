// Command migrate applies the SQL files in migrations/versions with ant's
// migration runner, which records each in the ant_migrations table and holds a
// lock so two deploys cannot migrate at once.
//
//	go run ./cmd/migrate up       apply pending migrations
//	go run ./cmd/migrate status   list applied and pending migrations
//
// It reads DATABASE_URL from the environment, not from .env.
package main

import (
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"

	"starter-echo/internal/model"
	"starter-echo/migrations"
)

func main() {
	migrate.Main[model.DB](postgres.Dialect, migrate.Config{Embedded: migrations.FS})
}
