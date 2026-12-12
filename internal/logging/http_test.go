package logging

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestRequestIDRejectsImplausibleClientIDs(t *testing.T) {
	e := echo.New()
	var seen string
	e.Use(RequestID())
	e.GET("/", func(c *echo.Context) error {
		seen = c.Response().Header().Get(echo.HeaderXRequestID)
		return c.NoContent(http.StatusNoContent)
	})

	for _, test := range []struct {
		name, sent string
		kept       bool
	}{
		{"UUID", "0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b", true},
		{"proxy ID", "8c4f2a9e1b3d5f70-SIN", true},
		{"dots and underscores", "svc.api_req-42", true},
		{"64 characters", strings.Repeat("a", 64), true},
		{"65 characters", strings.Repeat("a", 65), false},
		{"space", "abc def", false},
		{"quote", `abc"def`, false},
		{"non-ASCII", "réquest", false},
		{"missing", "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if test.sent != "" {
				req.Header.Set(echo.HeaderXRequestID, test.sent)
			}
			res := httptest.NewRecorder()
			e.ServeHTTP(res, req)
			got := res.Header().Get(echo.HeaderXRequestID)
			if got != seen {
				t.Fatalf("response ID %q differs from the handler's %q", got, seen)
			}
			if test.kept && got != test.sent {
				t.Fatalf("ID = %q, want the client's %q", got, test.sent)
			}
			if !test.kept && (got == test.sent || !validRequestID(got) || got == "") {
				t.Fatalf("ID = %q, want a generated ID", got)
			}
		})
	}
}
