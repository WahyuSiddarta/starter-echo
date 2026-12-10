package blacklist

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// fakeRedis answers MGet from a map, as Redis does: nil for a missing key.
type fakeRedis struct {
	values map[string]string
	err    error
}

func (f fakeRedis) MGet(_ context.Context, keys ...string) *redis.SliceCmd {
	out := make([]any, len(keys))
	for i, key := range keys {
		if value, ok := f.values[key]; ok {
			out[i] = value
		}
	}
	return redis.NewSliceResult(out, f.err)
}

func (f fakeRedis) Ping(context.Context) *redis.StatusCmd {
	return redis.NewStatusResult("PONG", f.err)
}

func TestRedisRevoked(t *testing.T) {
	const tokenID, userID = "token", "user"
	issuedAt := time.Now().Add(-time.Hour)
	unix := func(at time.Time) string { return strconv.FormatInt(at.Unix(), 10) }

	tests := []struct {
		name   string
		values map[string]string
		want   bool
	}{
		{name: "not listed", values: map[string]string{}, want: false},
		{name: "token listed", values: map[string]string{KeyPrefix + tokenID: "1"}, want: true},
		{name: "user cutoff after login", values: map[string]string{KeyPrefix + userID: unix(time.Now())}, want: true},
		{name: "user cutoff before login", values: map[string]string{KeyPrefix + userID: unix(issuedAt.Add(-time.Hour))}, want: false},
		{name: "user listed without a time", values: map[string]string{KeyPrefix + userID: "all"}, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			revoked, err := NewRedis(fakeRedis{values: test.values}).Revoked(context.Background(), tokenID, userID, issuedAt)
			if err != nil || revoked != test.want {
				t.Fatalf("Revoked = %v, %v; want %v", revoked, err, test.want)
			}
		})
	}

	failure := errors.New("connection refused")
	if _, err := NewRedis(fakeRedis{err: failure}).Revoked(context.Background(), tokenID, userID, issuedAt); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want the Redis error", err)
	}
}
