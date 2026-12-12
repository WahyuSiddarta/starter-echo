package middleware_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"starter-echo/internal/controller"
	"starter-echo/internal/middleware"
	"starter-echo/internal/router"
)

func TestPerIPRateLimitUsesClientIP(t *testing.T) {
	limits := middleware.NewRateLimiter()
	e := router.New(router.Dependencies{
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Handlers:   controller.New(controller.Dependencies{}),
		RateLimits: limits,
	})
	rate := middleware.Rate{Requests: 1, Per: time.Hour, Burst: 2}
	e.GET("/limited", func(c *echo.Context) error {
		return c.NoContent(http.StatusNoContent)
	}, limits.PerIP("test.limited", rate))

	request := func(address, forwarded string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/limited", nil)
		req.RemoteAddr = address
		req.Header.Set("X-Forwarded-For", forwarded)
		result := httptest.NewRecorder()
		e.ServeHTTP(result, req)
		return result
	}

	for i, want := range []string{"1", "0"} {
		res := request("192.0.2.1:1000", "192.0.2.99")
		if res.Code != http.StatusNoContent || res.Header().Get("X-RateLimit-Limit") != "2" || res.Header().Get("X-RateLimit-Remaining") != want {
			t.Fatalf("request %d = %d, headers %v", i, res.Code, res.Header())
		}
	}
	// A different port and a spoofed forwarding header are the same client.
	rejected := request("192.0.2.1:2000", "192.0.2.100")
	if rejected.Code != http.StatusTooManyRequests ||
		rejected.Header().Get("X-RateLimit-Remaining") != "0" ||
		rejected.Header().Get("Retry-After") != "3600" ||
		!strings.Contains(rejected.Body.String(), `"status":"ERR"`) {
		t.Fatalf("rejected request = %d, headers %v, body %s", rejected.Code, rejected.Header(), rejected.Body)
	}
	if other := request("192.0.2.2:1000", "192.0.2.99"); other.Code != http.StatusNoContent {
		t.Fatalf("other client status = %d", other.Code)
	}
}

func TestRateLimitNamesHaveSeparateBudgets(t *testing.T) {
	limits := middleware.NewRateLimiter()
	e := echo.NewWithConfig(echo.Config{HTTPErrorHandler: controller.HandleHTTPError})
	rate := middleware.Rate{Requests: 1, Per: time.Hour, Burst: 1}
	ok := func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) }
	e.GET("/a", ok, limits.PerIP("a", rate))
	e.GET("/b", ok, limits.PerIP("b", rate))
	e.POST("/check", func(c *echo.Context) error {
		if err := limits.Check(c, "a", c.QueryParam("who"), rate); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})

	status := func(method, path string) int {
		res := httptest.NewRecorder()
		e.ServeHTTP(res, httptest.NewRequest(method, path, nil))
		return res.Code
	}
	for _, test := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/a", http.StatusNoContent},
		{http.MethodGet, "/a", http.StatusTooManyRequests},
		{http.MethodGet, "/b", http.StatusNoContent},
		{http.MethodPost, "/check?who=user@example.com", http.StatusNoContent},
		{http.MethodPost, "/check?who=user@example.com", http.StatusTooManyRequests},
		{http.MethodPost, "/check?who=other@example.com", http.StatusNoContent},
	} {
		if got := status(test.method, test.path); got != test.want {
			t.Fatalf("%s %s = %d, want %d", test.method, test.path, got, test.want)
		}
	}
}

func TestInvalidRateLimitPanicsAtRegistration(t *testing.T) {
	limits := middleware.NewRateLimiter()
	for _, rate := range []middleware.Rate{
		{Requests: 0, Per: time.Minute, Burst: 1},
		{Requests: 1, Per: 0, Burst: 1},
		{Requests: 1, Per: time.Minute, Burst: 0},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("rate %+v did not panic", rate)
				}
			}()
			limits.PerIP("invalid", rate)
		}()
	}
}
