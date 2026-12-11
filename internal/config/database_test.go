package config

import (
	"strings"
	"testing"
)

func TestDatabaseConfigurationIsIndependentOfJWT(t *testing.T) {
	t.Setenv("PORT", "8080")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("LOG_SAMPLE_PERCENT", "10")
	t.Setenv("TELEGRAM_BOT_TOKEN", "")
	t.Setenv("TELEGRAM_CHAT_ID", "")
	t.Setenv("TELEGRAM_WORKER", "2")
	t.Setenv("TELEGRAM_CHANNEL_BUFFER", "64")

	t.Setenv("DATABASE_URL", "postgres://user:password@localhost:5432/starter")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("PASSWORD_PEPPER", "")
	cfg, err := load(readEnvironment())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database == nil || len(cfg.JWTKey) != 0 {
		t.Fatal("expected PostgreSQL configuration with JWT disabled")
	}

	t.Setenv("JWT_SECRET", strings.Repeat("ab", 32))
	t.Setenv("PASSWORD_PEPPER", strings.Repeat("cd", 32))
	cfg, err = load(readEnvironment())
	if err != nil || cfg.Database == nil || len(cfg.JWTKey) != 32 {
		t.Fatalf("expected PostgreSQL and JWT configuration, error = %v", err)
	}

	t.Setenv("DATABASE_URL", "")
	if _, err := load(readEnvironment()); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected a configuration error for JWT without PostgreSQL, got %v", err)
	}
}
