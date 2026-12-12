package config

import (
	"strings"
	"testing"
)

func TestPasswordPepper(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("DATABASE_URL", "postgres://user:password@localhost:5432/starter")
	t.Setenv("DB_MAX_CONNS", "8")
	jwtSecret := strings.Repeat("ab", 32)

	tests := []struct {
		name      string
		jwt       string
		pepper    string
		wantError string
	}{
		{name: "valid", jwt: jwtSecret, pepper: strings.Repeat("cd", 32)},
		{name: "auth disabled", jwt: "", pepper: ""},
		{name: "missing with auth", jwt: jwtSecret, pepper: "", wantError: "PASSWORD_PEPPER is required"},
		{name: "not hex", jwt: jwtSecret, pepper: strings.Repeat("zz", 32), wantError: "64 hexadecimal"},
		{name: "too short", jwt: jwtSecret, pepper: strings.Repeat("cd", 16), wantError: "64 hexadecimal"},
		{name: "without auth", jwt: "", pepper: strings.Repeat("cd", 32), wantError: "JWT_SECRET is required"},
		{name: "same as JWT secret", jwt: jwtSecret, pepper: jwtSecret, wantError: "must differ"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("JWT_SECRET", test.jwt)
			t.Setenv("PASSWORD_PEPPER", test.pepper)
			cfg, err := load(readEnvironment())
			if test.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
				if test.pepper != "" && len(cfg.PasswordPepper) != 32 {
					t.Fatalf("PasswordPepper has %d bytes, want 32", len(cfg.PasswordPepper))
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("load error = %v, want it to contain %q", err, test.wantError)
			}
		})
	}
}
