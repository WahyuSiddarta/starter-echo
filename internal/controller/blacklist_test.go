package controller

import (
	"strconv"
	"testing"
	"time"
)

func TestRevokedInRedis(t *testing.T) {
	issuedAt := time.Now().Add(-time.Hour)
	unix := func(at time.Time) string { return strconv.FormatInt(at.Unix(), 10) }

	for _, test := range []struct {
		name                  string
		tokenEntry, userEntry any
		want                  bool
	}{
		{"not listed", nil, nil, false},
		{"token listed", "1", nil, true},
		{"user cutoff after login", nil, unix(time.Now()), true},
		{"user cutoff before login", nil, unix(issuedAt.Add(-time.Hour)), false},
		{"user listed without a time", nil, "all", true},
	} {
		if got := revokedInRedis(test.tokenEntry, test.userEntry, issuedAt); got != test.want {
			t.Errorf("%s: revoked = %v, want %v", test.name, got, test.want)
		}
	}
}
