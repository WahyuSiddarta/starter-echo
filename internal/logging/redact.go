package logging

import (
	"net/url"
	"strings"
)

// redactedValue replaces the value of a sensitive query parameter in logs.
const redactedValue = "REDACTED"

// sensitiveQueryParts marks a query parameter as sensitive when its
// normalized name (lowercase, without "-" and "_") contains one of them.
var sensitiveQueryParts = []string{
	"token", "password", "passwd", "secret", "apikey", "signature",
	"auth", "session", "credential", "jwt", "otp",
}

// sensitiveQueryNames are short names that are sensitive only as a whole,
// such as an OAuth code, since a substring match would catch too much.
var sensitiveQueryNames = map[string]bool{
	"code": true, "key": true, "sig": true, "pin": true, "state": true,
}

// redactURI returns the request path and query for logs, with the values of
// sensitive query parameters replaced. Other parameters, and the order and
// encoding of all of them, stay as the client sent them.
func redactURI(u *url.URL) string {
	path := u.EscapedPath()
	if u.RawQuery == "" {
		return path
	}
	pairs := strings.Split(u.RawQuery, "&")
	for i, pair := range pairs {
		rawName, _, hasValue := strings.Cut(pair, "=")
		name, err := url.QueryUnescape(rawName)
		if err != nil {
			name = rawName
		}
		if hasValue && isSensitiveQueryName(name) {
			pairs[i] = rawName + "=" + redactedValue
		}
	}
	return path + "?" + strings.Join(pairs, "&")
}

func isSensitiveQueryName(name string) bool {
	normalized := strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(name))
	if sensitiveQueryNames[normalized] {
		return true
	}
	for _, part := range sensitiveQueryParts {
		if strings.Contains(normalized, part) {
			return true
		}
	}
	return false
}
