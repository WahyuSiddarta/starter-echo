package logging

import (
	"net/url"
	"testing"
)

func TestRedactURI(t *testing.T) {
	for raw, want := range map[string]string{
		"/orders":                       "/orders",
		"/orders?page=2&limit=10":       "/orders?page=2&limit=10",
		"/reset?token=abc&page=2":       "/reset?token=REDACTED&page=2",
		"/cb?code=xyz&state=s1&lang=en": "/cb?code=REDACTED&state=REDACTED&lang=en",
		"/x?API_KEY=1&access-token=2":   "/x?API_KEY=REDACTED&access-token=REDACTED",
		"/x?Password=p%26w&postcode=12": "/x?Password=REDACTED&postcode=12",
		"/x?flag&token":                 "/x?flag&token",
		"/files/a%20b?sig=1":            "/files/a%20b?sig=REDACTED",
		"/x?session%5Fid=1":             "/x?session%5Fid=REDACTED",
	} {
		u, err := url.ParseRequestURI(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := redactURI(u); got != want {
			t.Errorf("redactURI(%q) = %q, want %q", raw, got, want)
		}
	}
}
