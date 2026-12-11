package config

import (
	"strings"
	"testing"
)

func TestHTTPSettings(t *testing.T) {
	t.Setenv("CLIENT_IP_HEADER", "CF-Connecting-IP")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://App.Example.com, http://localhost:3000")
	t.Setenv("CORS_ALLOW_LOCALHOST", "true")
	settings, err := loadHTTP(readEnvironment())
	if err != nil {
		t.Fatal(err)
	}
	if settings.ClientIPHeader != "CF-Connecting-IP" {
		t.Fatalf("ClientIPHeader = %q", settings.ClientIPHeader)
	}
	if settings.CORSOrigins[0] != "https://app.example.com" || !settings.CORSAllowLocalhost || !settings.CORSEnabled() {
		t.Fatalf("unexpected CORS settings: %+v", settings)
	}

	for name, value := range map[string]string{
		"CLIENT_IP_HEADER":     "Bad Header",
		"CORS_ALLOWED_ORIGINS": "https://app.example.com/path",
		"CORS_ALLOW_LOCALHOST": "yes",
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)
			if _, err := loadHTTP(readEnvironment()); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("error = %v, want a %s error", err, name)
			}
		})
	}
	t.Setenv("CORS_ALLOWED_ORIGINS", "*")
	if _, err := loadHTTP(readEnvironment()); err == nil {
		t.Fatal("a wildcard origin was accepted")
	}
}
