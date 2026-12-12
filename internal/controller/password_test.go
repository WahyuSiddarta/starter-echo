package controller

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
)

func TestHashSlotsWaitThenReject(t *testing.T) {
	wait := hashWait
	hashWait = 50 * time.Millisecond
	t.Cleanup(func() { hashWait = wait })

	h := &Controller{hashSlots: make(chan struct{}, 1)}
	h.hashSlots <- struct{}{} // another hash holds the only slot

	// A slot freed during the wait is taken.
	go func() {
		time.Sleep(10 * time.Millisecond)
		<-h.hashSlots
	}()
	if err := h.acquireHashSlot(context.Background()); err != nil {
		t.Fatalf("waiting for a freed slot: %v", err)
	}

	// With the slot still held, the wait ends in 503.
	err := h.acquireHashSlot(context.Background())
	var httpErr *echo.HTTPError
	if !errors.As(err, &httpErr) || httpErr.Code != http.StatusServiceUnavailable {
		t.Fatalf("busy error = %v, want 503", err)
	}

	// A cancelled request stops waiting.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := h.acquireHashSlot(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled wait = %v", err)
	}
}
