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

	"starter-echo/internal/config"
	"starter-echo/internal/controller"
	"starter-echo/internal/middleware"
	"starter-echo/internal/router"
)

func TestGlobalRateLimiterUsesClientIP(t *testing.T) {
	rate, burst := middleware.Limit(0.5), 1
	e := router.New(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, controller.New(nil, nil, nil, nil), nil, config.HTTP{}, nil)
	e.GET("/limited", func(c *echo.Context) error {
		return c.NoContent(http.StatusNoContent)
	}, middleware.GlobalRateLimiter(&rate, &burst))

	request := func(address, forwarded string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/limited", nil)
		req.RemoteAddr = address
		req.Header.Set("X-Forwarded-For", forwarded)
		result := httptest.NewRecorder()
		e.ServeHTTP(result, req)
		return result
	}

	first := request("192.0.2.1:1000", "192.0.2.99")
	if first.Code != http.StatusNoContent || first.Header().Get("X-RateLimit-Limit") != "0.5" {
		t.Fatalf("first request = %d, headers %v", first.Code, first.Header())
	}
	rejected := request("192.0.2.1:2000", "192.0.2.100")
	if rejected.Code != http.StatusTooManyRequests ||
		rejected.Header().Get("X-RateLimit-Remaining") != "0" ||
		rejected.Header().Get("Retry-After") == "" ||
		!strings.Contains(rejected.Body.String(), `"status":"ERR"`) {
		t.Fatalf("rejected request = %d, headers %v, body %s", rejected.Code, rejected.Header(), rejected.Body)
	}
	if other := request("192.0.2.2:1000", "192.0.2.99"); other.Code != http.StatusNoContent {
		t.Fatalf("other client status = %d", other.Code)
	}
}

func TestTokenBucketDoesNotRoundWaitDown(t *testing.T) {
	limiter := middleware.NewLimiterWithWindow(2, 1, middleware.TimeWindow(time.Nanosecond))
	const now = int64(100)
	if !limiter.AllowN(now, 1) || limiter.AllowN(now, 1) || !limiter.AllowN(now+1, 1) {
		t.Fatal("expected an initial token, rejection at the same timestamp, and refill after 1 ns")
	}
}

func TestTokenBucketDoesNotRefillTwiceAfterClockMovesBack(t *testing.T) {
	limiter := middleware.NewLimiter(1, 2)
	now := int64(time.Second)
	if !limiter.AllowN(now, 1) || !limiter.AllowN(now-1, 1) {
		t.Fatal("expected both burst tokens")
	}
	if limiter.AllowN(now+int64(time.Second)-1, 1) {
		t.Fatal("older timestamp moved the refill baseline backwards")
	}
}
