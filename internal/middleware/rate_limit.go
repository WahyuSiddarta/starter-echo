package middleware

import (
	"container/list"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
)

// Each middleware instance owns its buckets.
type clientLimiters struct {
	mu      sync.Mutex
	clients map[string]*list.Element
	idle    list.List
	rate    Limit
	burst   int
	window  TimeWindow
	idleTTL time.Duration
}

type rateClient struct {
	key      string
	limiter  *Limiter
	lastSeen time.Time
}

func (s *clientLimiters) take(key string) (bool, float64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	// Evict only after enough idle time to refill an empty bucket. Limit
	// cleanup work per request so an idle backlog cannot stall admission.
	for range 64 {
		entry := s.idle.Front()
		if entry == nil {
			break
		}
		client := entry.Value.(*rateClient)
		if now.Sub(client.lastSeen) < s.idleTTL {
			break
		}
		delete(s.clients, client.key)
		s.idle.Remove(entry)
	}

	entry := s.clients[key]
	if entry == nil {
		client := &rateClient{key: key, limiter: NewLimiterWithWindow(s.rate, s.burst, s.window)}
		entry = s.idle.PushBack(client)
		s.clients[key] = entry
	}
	client := entry.Value.(*rateClient)
	client.lastSeen = now
	s.idle.MoveToBack(entry)

	timestamp := now.UnixNano()
	allowed := client.limiter.AllowN(timestamp, 1)
	return allowed, client.limiter.TokensAt(timestamp)
}

// RateLimiterMiddleware limits authenticated callers using a verified subject.
// Register it after the authentication middleware that supplies subject.
func RateLimiterMiddleware(rateLimit *Limit, bucketLimit *int, window TimeWindow, subject func(*echo.Context) string) echo.MiddlewareFunc {
	return rateLimiterMiddleware(rateLimit, bucketLimit, window, subject, "X-Private-RateLimit-")
}

// GlobalRateLimiter limits requests per client IP per minute.
// It uses Echo's IP extractor, which defaults to the direct peer.
func GlobalRateLimiter(rateLimit *Limit, bucketLimit *int) echo.MiddlewareFunc {
	return rateLimiterMiddleware(rateLimit, bucketLimit, PerMinute, (*echo.Context).RealIP, "X-RateLimit-")
}

func rateLimiterMiddleware(rateLimit *Limit, bucketLimit *int, window TimeWindow, key func(*echo.Context) string, header string) echo.MiddlewareFunc {
	if key == nil || rateLimit == nil || bucketLimit == nil || window <= 0 || *rateLimit <= 0 ||
		*rateLimit == Inf || math.IsNaN(float64(*rateLimit)) || math.IsInf(float64(*rateLimit), 0) || *bucketLimit <= 0 {
		return func(echo.HandlerFunc) echo.HandlerFunc {
			return func(*echo.Context) error { return echo.ErrTooManyRequests }
		}
	}

	clients := &clientLimiters{
		clients: make(map[string]*list.Element),
		rate:    *rateLimit,
		burst:   *bucketLimit,
		window:  window,
		idleTTL: max(10*time.Minute, rateLimit.durationFromTokens(float64(*bucketLimit), window)),
	}
	limitHeader := strconv.FormatFloat(float64(clients.rate), 'f', -1, 64)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			identity := key(c)
			if identity == "" {
				return echo.ErrUnauthorized
			}

			allowed, tokens := clients.take(identity)
			headers := c.Response().Header()
			headers.Set(header+"Limit", limitHeader)
			headers.Set(header+"Remaining", strconv.Itoa(int(tokens)))
			if !allowed {
				wait := clients.rate.durationFromTokens(1-tokens, window)
				headers.Set("Retry-After", strconv.FormatInt(int64(math.Ceil(wait.Seconds())), 10))
				return echo.ErrTooManyRequests
			}
			return next(c)
		}
	}
}
