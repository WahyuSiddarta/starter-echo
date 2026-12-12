package config

import (
	"strings"
	"testing"
)

func TestLogSQL(t *testing.T) {
	setRequiredEnv(t)

	for value, want := range map[string]bool{"true": true, "TRUE": true, "false": false} {
		t.Setenv("LOG_SQL", value)
		cfg, err := load(readEnvironment())
		if err != nil {
			t.Fatalf("LOG_SQL=%q: %v", value, err)
		}
		if cfg.Logging.SQL != want {
			t.Fatalf("LOG_SQL=%q: SQL = %v, want %v", value, cfg.Logging.SQL, want)
		}
	}

	for _, value := range []string{"", "yes", "1"} {
		t.Setenv("LOG_SQL", value)
		if _, err := load(readEnvironment()); err == nil || !strings.Contains(err.Error(), "LOG_SQL") {
			t.Fatalf("LOG_SQL=%q: error = %v, want a LOG_SQL error", value, err)
		}
	}

	t.Setenv("LOG_SQL", "true")
	env := readEnvironment()
	t.Setenv("LOG_SQL", "false")
	settings, err := load(env)
	if err != nil || !settings.Logging.SQL {
		t.Fatalf("captured LOG_SQL = %v, error = %v; want true and no error", settings.Logging.SQL, err)
	}
}
