package config

import (
	"strings"
	"testing"
	"time"
)

// setRequiredEnv sets a valid environment with Telegram configured and
// PostgreSQL, Redis, and auth disabled.
func setRequiredEnv(t *testing.T) {
	t.Helper()
	for name, value := range map[string]string{
		"PORT":                    "8080",
		"LOG_LEVEL":               "info",
		"LOG_SAMPLE_PERCENT":      "10",
		"LOG_SQL":                 "false",
		"TELEGRAM_BOT_TOKEN":      "123456:test-token",
		"TELEGRAM_CHAT_ID":        "-1001234567890",
		"TELEGRAM_WORKER":         "2",
		"TELEGRAM_CHANNEL_BUFFER": "64",
		"SHUTDOWN_DELAY":          "0s",
		"SHUTDOWN_TIMEOUT":        "10s",
		"DATABASE_URL":            "",
		"DB_MAX_CONNS":            "",
		"REDIS_URL":               "",
		"JWT_SECRET":              "",
		"PASSWORD_PEPPER":         "",
	} {
		t.Setenv(name, value)
	}
}

func TestTelegramIsRequired(t *testing.T) {
	setRequiredEnv(t)
	cfg, err := load(readEnvironment())
	if err != nil || cfg.Telegram.BotToken == "" || cfg.Telegram.ChatID == "" {
		t.Fatalf("valid Telegram settings: %+v, %v", cfg.Telegram, err)
	}
	t.Setenv("TELEGRAM_CHAT_ID", "@alerts_channel")
	if _, err := load(readEnvironment()); err != nil {
		t.Fatalf("@username chat ID: %v", err)
	}

	for _, test := range []struct{ name, value string }{
		{"TELEGRAM_BOT_TOKEN", ""},
		{"TELEGRAM_BOT_TOKEN", "not a token"},
		{"TELEGRAM_CHAT_ID", ""},
		{"TELEGRAM_CHAT_ID", "0"},
		{"TELEGRAM_CHAT_ID", "alerts"},
	} {
		t.Run(test.name+"="+test.value, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv(test.name, test.value)
			if _, err := load(readEnvironment()); err == nil || !strings.Contains(err.Error(), test.name) {
				t.Fatalf("error = %v, want a %s error", err, test.name)
			}
		})
	}
}

func TestDatabaseMaxConnsIsRequired(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("DATABASE_URL", "postgres://user:password@localhost:5432/starter")
	for _, value := range []string{"", "0", "-1", "ten", "70000"} {
		t.Setenv("DB_MAX_CONNS", value)
		if _, err := load(readEnvironment()); err == nil || !strings.Contains(err.Error(), "DB_MAX_CONNS") {
			t.Fatalf("DB_MAX_CONNS=%q: error = %v, want a DB_MAX_CONNS error", value, err)
		}
	}
	t.Setenv("DB_MAX_CONNS", "12")
	cfg, err := load(readEnvironment())
	if err != nil || cfg.Database == nil || cfg.Database.MaxConns != 12 || cfg.Database.Conn == nil {
		t.Fatalf("DB_MAX_CONNS=12: %+v, %v", cfg.Database, err)
	}
}

func TestShutdownSettings(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("SHUTDOWN_DELAY", "5s")
	t.Setenv("SHUTDOWN_TIMEOUT", "30s")
	cfg, err := load(readEnvironment())
	if err != nil || cfg.Shutdown.Delay != 5*time.Second || cfg.Shutdown.Timeout != 30*time.Second {
		t.Fatalf("shutdown = %+v, %v", cfg.Shutdown, err)
	}
	for name, value := range map[string]string{
		"SHUTDOWN_DELAY":   "-1s",
		"SHUTDOWN_TIMEOUT": "0s",
	} {
		setRequiredEnv(t)
		t.Setenv(name, value)
		if _, err := load(readEnvironment()); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("%s=%q: error = %v", name, value, err)
		}
	}
}
