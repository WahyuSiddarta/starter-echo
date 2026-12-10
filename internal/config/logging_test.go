package config

import (
	"strings"
	"testing"
)

func TestLogSQL(t *testing.T) {
	t.Setenv("PORT", "8080")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("LOG_SAMPLE_PERCENT", "10")
	t.Setenv("TELEGRAM_WORKER", "2")
	t.Setenv("TELEGRAM_CHANNEL_BUFFER", "64")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("PASSWORD_PEPPER", "")
	t.Setenv("TELEGRAM_BOT_TOKEN", "")
	t.Setenv("TELEGRAM_CHAT_ID", "")

	for value, want := range map[string]bool{"true": true, "TRUE": true, "false": false} {
		t.Setenv("LOG_SQL", value)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("LOG_SQL=%q: %v", value, err)
		}
		if cfg.Logging.SQL != want {
			t.Fatalf("LOG_SQL=%q: SQL = %v, want %v", value, cfg.Logging.SQL, want)
		}
	}

	for _, value := range []string{"", "yes", "1"} {
		t.Setenv("LOG_SQL", value)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "LOG_SQL") {
			t.Fatalf("LOG_SQL=%q: error = %v, want a LOG_SQL error", value, err)
		}
	}
}
