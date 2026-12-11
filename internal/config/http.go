package config

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// HTTP holds the settings for client addresses and browser access.
type HTTP struct {
	// ClientIPHeader names the header a proxy puts the client's IP in, such as
	// CF-Connecting-IP. Empty means the direct peer is the client.
	ClientIPHeader string
	// CORSOrigins are the exact browser origins allowed to call the API.
	CORSOrigins []string
	// CORSAllowLocalhost also allows any http://localhost or http://127.0.0.1
	// origin, on any port, for local development.
	CORSAllowLocalhost bool
}

// CORSEnabled reports whether any browser origin is allowed.
func (h HTTP) CORSEnabled() bool {
	return len(h.CORSOrigins) > 0 || h.CORSAllowLocalhost
}

var headerNamePattern = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

func loadHTTP(env environment) (HTTP, error) {
	header := env.orDefault("CLIENT_IP_HEADER", "")
	if header != "" && !headerNamePattern.MatchString(header) {
		return HTTP{}, errors.New("CLIENT_IP_HEADER must be a header name such as CF-Connecting-IP")
	}
	origins, err := parseOrigins(env.orDefault("CORS_ALLOWED_ORIGINS", ""))
	if err != nil {
		return HTTP{}, err
	}
	allowLocalhost, err := env.parseBool("CORS_ALLOW_LOCALHOST", "false")
	if err != nil {
		return HTTP{}, err
	}
	return HTTP{ClientIPHeader: header, CORSOrigins: origins, CORSAllowLocalhost: allowLocalhost}, nil
}

// parseOrigins reads a comma-separated list of origins such as
// https://app.example.com. Each must be a scheme and host with an optional port,
// and nothing else.
func parseOrigins(value string) ([]string, error) {
	if value == "" {
		return nil, nil
	}
	var origins []string
	for _, item := range strings.Split(value, ",") {
		origin := strings.TrimSpace(item)
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil ||
			strings.Contains(origin, "*") {
			return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS must list origins such as https://app.example.com: %q is invalid", origin)
		}
		origins = append(origins, strings.ToLower(origin))
	}
	return origins, nil
}

// parseBool reads a true or false setting.
func (env environment) parseBool(name, fallback string) (bool, error) {
	switch strings.ToLower(env.orDefault(name, fallback)) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("%s must be true or false", name)
}
