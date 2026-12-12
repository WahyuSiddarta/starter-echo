package middleware

import (
	"testing"
	"time"
)

func TestRateLimiterGCRA(t *testing.T) {
	limiter := NewRateLimiter()
	rate := Rate{Requests: 1, Per: time.Second, Burst: 3}
	now := time.Unix(1_000_000, 0)

	for i, want := range []int{2, 1, 0} {
		if got := limiter.take("key", rate, now); !got.allowed || got.remaining != want {
			t.Fatalf("burst request %d = %+v, want allowed with %d remaining", i, got, want)
		}
	}
	if got := limiter.take("key", rate, now.Add(300*time.Millisecond)); got.allowed || got.retryAfter != 700*time.Millisecond {
		t.Fatalf("over the burst = %+v, want rejected for 700ms", got)
	}
	if got := limiter.take("key", rate, now.Add(time.Second)); !got.allowed || got.remaining != 0 {
		t.Fatalf("after one interval = %+v, want one request allowed", got)
	}
	if got := limiter.take("other", rate, now); !got.allowed {
		t.Fatal("another key shared the budget")
	}

	// A full budget is swept from memory.
	limiter.take("key", rate, now.Add(time.Hour))
	if _, kept := limiter.tats["other"]; kept {
		t.Fatal("an expired key was not swept")
	}
}
