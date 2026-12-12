package router

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"starter-echo/internal/config"
	"starter-echo/internal/controller"
)

func TestIPExtractor(t *testing.T) {
	tests := []struct {
		name   string
		header string
		value  string
		want   string
	}{
		{name: "no header configured ignores headers", value: "198.51.100.1", want: "203.0.113.9"},
		{name: "configured header", header: "CF-Connecting-IP", value: "198.51.100.1", want: "198.51.100.1"},
		{name: "IPv6", header: "CF-Connecting-IP", value: "2001:db8::1", want: "2001:db8::1"},
		{name: "missing header", header: "CF-Connecting-IP", want: "203.0.113.9"},
		{name: "not an IP", header: "CF-Connecting-IP", value: "198.51.100.1, 10.0.0.1", want: "203.0.113.9"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = "203.0.113.9:1234"
			if test.value != "" {
				req.Header.Set("CF-Connecting-IP", test.value)
			}
			if got := ipExtractor(test.header)(req); got != test.want {
				t.Fatalf("client IP = %q, want %q", got, test.want)
			}
		})
	}
}

func TestCORS(t *testing.T) {
	settings := config.HTTP{CORSOrigins: []string{"https://app.example.com"}, CORSAllowLocalhost: true}
	e := New(Dependencies{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Handlers: controller.New(controller.Dependencies{}), HTTP: settings})

	for origin, allowed := range map[string]bool{
		"https://app.example.com":  true,
		"http://localhost:5173":    true,
		"http://127.0.0.1:3000":    true,
		"https://evil.example.com": false,
		"http://localhost.evil.io": false,
	} {
		req := httptest.NewRequest(http.MethodOptions, "/health", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		res := httptest.NewRecorder()
		e.ServeHTTP(res, req)
		if got := res.Header().Get("Access-Control-Allow-Origin") == origin; got != allowed {
			t.Errorf("origin %s: allowed = %v, want %v", origin, got, allowed)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	e := New(Dependencies{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Handlers: controller.New(controller.Dependencies{})})
	res := httptest.NewRecorder()
	e.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/health", nil))
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "no-referrer",
	} {
		if got := res.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if origin := res.Header().Get("Access-Control-Allow-Origin"); origin != "" {
		t.Errorf("CORS header set with CORS disabled: %q", origin)
	}
}
