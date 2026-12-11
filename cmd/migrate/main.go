// Command migrate applies the SQL files in migrations/versions with ant's
// migration runner, which records each in the ant_migrations table and holds a
// lock so two deploys cannot migrate at once.
//
//	go run ./cmd/migrate up       apply pending migrations
//	go run ./cmd/migrate status   list applied and pending migrations
//
// The default connection string is loaded through internal/config.
package main

import (
	"os"
	"slices"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"

	"starter-echo/internal/config"
	"starter-echo/internal/model"
	"starter-echo/migrations"
)

func main() {
	settings := config.LoadMigration()
	if len(os.Args) > 1 && settings.DatabaseURL != "" {
		// The ant CLI prefers --dsn over its environment fallback. Put the
		// default first so an explicit --dsn later in the command wins.
		os.Args = slices.Insert(os.Args, 2, "--dsn="+settings.DatabaseURL)
	}
	migrate.Main[model.DB](postgres.Dialect, migrate.Config{Embedded: migrations.FS})
}
