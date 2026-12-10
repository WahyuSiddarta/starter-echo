package middleware_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"starter-echo/internal/controller"
	"starter-echo/internal/middleware"
)

// memoryStore stands in for Redis.
type memoryStore struct {
	mu     sync.Mutex
	values map[string][]byte
	locks  map[string]bool
}

func (m *memoryStore) Get(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.values[key], nil
}

func (m *memoryStore) Set(_ context.Context, key string, value []byte, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[key] = value
	return nil
}

func (m *memoryStore) Lock(_ context.Context, key string) (func(context.Context), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.locks[key] {
		return nil, middleware.ErrLockTaken
	}
	m.locks[key] = true
	return func(context.Context) {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.locks, key)
	}, nil
}

func TestIdempotency(t *testing.T) {
	idempotency := middleware.NewIdempotencyWithStore(&memoryStore{values: map[string][]byte{}, locks: map[string]bool{}})
	e := echo.NewWithConfig(echo.Config{
		Logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
		HTTPErrorHandler: controller.HandleHTTPError,
	})

	var runs int
	release := make(chan struct{})
	started := make(chan struct{})
	e.POST("/orders", func(c *echo.Context) error {
		runs++
		body, _ := io.ReadAll(c.Request().Body)
		return c.String(http.StatusCreated, "order:"+string(body))
	}, idempotency.Require())
	e.POST("/slow", func(c *echo.Context) error {
		close(started)
		<-release
		return c.NoContent(http.StatusNoContent)
	}, idempotency.Require())
	e.POST("/invalid", func(*echo.Context) error {
		runs++
		return echo.NewHTTPError(http.StatusConflict, "Already exists")
	}, idempotency.Require())
	e.POST("/broken", func(*echo.Context) error {
		runs++
		return errors.New("database down")
	}, idempotency.Require())

	send := func(path, key, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		if key != "" {
			req.Header.Set(middleware.IdempotencyHeader, key)
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	if rec := send("/orders", "", "a"); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing key = %d", rec.Code)
	}

	// A repeat replays the first response without running the handler.
	first := send("/orders", "key-1", "a")
	repeat := send("/orders", "key-1", "a")
	if first.Code != http.StatusCreated || repeat.Code != http.StatusCreated || repeat.Body.String() != "order:a" ||
		repeat.Header().Get(middleware.IdempotentReplayedHeader) != "true" || runs != 1 {
		t.Fatalf("repeat = %d %q, runs %d", repeat.Code, repeat.Body, runs)
	}
	if rec := send("/orders", "key-1", "b"); rec.Code != http.StatusUnprocessableEntity || runs != 1 {
		t.Fatalf("reused key with another body = %d", rec.Code)
	}
	if rec := send("/orders", "key-2", "b"); rec.Code != http.StatusCreated || runs != 2 {
		t.Fatalf("new key = %d, runs %d", rec.Code, runs)
	}

	// Client errors are replayed; server errors run again.
	runs = 0
	send("/invalid", "key-3", "")
	if rec := send("/invalid", "key-3", ""); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), `"status":"ERR"`) || runs != 1 {
		t.Fatalf("replayed client error = %d %s, runs %d", rec.Code, rec.Body, runs)
	}
	runs = 0
	send("/broken", "key-4", "")
	if rec := send("/broken", "key-4", ""); rec.Code != http.StatusInternalServerError || runs != 2 {
		t.Fatalf("server error = %d, runs %d", rec.Code, runs)
	}

	// While the first request runs, a repeat gets PENDING.
	done := make(chan *httptest.ResponseRecorder)
	go func() { done <- send("/slow", "key-5", "") }()
	<-started
	pending := send("/slow", "key-5", "")
	if pending.Code != http.StatusAccepted || !strings.Contains(pending.Body.String(), `"status":"PENDING"`) ||
		pending.Header().Get("Retry-After") == "" {
		t.Fatalf("pending = %d %s", pending.Code, pending.Body)
	}
	close(release)
	if rec := <-done; rec.Code != http.StatusNoContent {
		t.Fatalf("slow = %d", rec.Code)
	}
	if rec := send("/slow", "key-5", ""); rec.Code != http.StatusNoContent || rec.Header().Get(middleware.IdempotentReplayedHeader) != "true" {
		t.Fatalf("after slow = %d", rec.Code)
	}

	// Without Redis or a database the middleware does nothing.
	var disabled *middleware.Idempotency
	e.POST("/plain", func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) }, disabled.Require())
	if rec := send("/plain", "", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("disabled = %d", rec.Code)
	}
}
