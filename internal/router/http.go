package router

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/labstack/echo/v5"
	echomiddleware "github.com/labstack/echo/v5/middleware"

	"starter-echo/internal/config"
	"starter-echo/internal/middleware"
)

// ipExtractor returns how Echo finds the client IP for c.RealIP, the rate
// limiters, and request logs. With a header configured, such as Cloudflare's
// CF-Connecting-IP, it takes the IP from that header and falls back to the
// direct peer when the header is missing or not a single IP.
func ipExtractor(header string) echo.IPExtractor {
	direct := echo.ExtractIPDirect()
	if header == "" {
		return direct
	}
	return func(req *http.Request) string {
		if ip := net.ParseIP(strings.TrimSpace(req.Header.Get(header))); ip != nil {
			return ip.String()
		}
		return direct(req)
	}
}

// corsMiddleware allows the configured browser origins, and any localhost
// origin when CORS_ALLOW_LOCALHOST is on. Clients authenticate with bearer
// tokens, not cookies, so credentials are not allowed.
func corsMiddleware(settings config.HTTP) echo.MiddlewareFunc {
	allowed := make(map[string]bool, len(settings.CORSOrigins))
	for _, origin := range settings.CORSOrigins {
		allowed[origin] = true
	}
	return echomiddleware.CORSWithConfig(echomiddleware.CORSConfig{
		UnsafeAllowOriginFunc: func(_ *echo.Context, origin string) (string, bool, error) {
			if allowed[strings.ToLower(origin)] || (settings.CORSAllowLocalhost && isLocalhostOrigin(origin)) {
				return origin, true, nil
			}
			return "", false, nil
		},
		AllowMethods: []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete},
		AllowHeaders: []string{echo.HeaderAuthorization, echo.HeaderContentType, echo.HeaderXRequestID, middleware.IdempotencyHeader},
		ExposeHeaders: []string{
			echo.HeaderXRequestID, "Retry-After", middleware.IdempotentReplayedHeader,
			"X-RateLimit-Limit", "X-RateLimit-Remaining",
			"X-Private-RateLimit-Limit", "X-Private-RateLimit-Remaining",
		},
		MaxAge: 600,
	})
}

func isLocalhostOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// securityHeaders sets headers suited to a JSON API: no MIME sniffing, no
// framing, no referrer, and a policy that lets a response load nothing. HSTS
// belongs at the TLS edge (Cloudflare or nginx), which knows the connection
// was HTTPS.
func securityHeaders() echo.MiddlewareFunc {
	return echomiddleware.SecureWithConfig(echomiddleware.SecureConfig{
		XSSProtection:         "0",
		ContentTypeNosniff:    "nosniff",
		XFrameOptions:         "DENY",
		ContentSecurityPolicy: "default-src 'none'; frame-ancestors 'none'",
		ReferrerPolicy:        "no-referrer",
	})
}
