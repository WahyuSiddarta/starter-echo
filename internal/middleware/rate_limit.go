package middleware

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
)

// Rate is a rate limit: on average Requests per Per, with up to Burst
// requests at once. Rate{Requests: 10, Per: time.Minute, Burst: 5} allows 5
// requests immediately, then one every 6 seconds.
type Rate struct {
	Requests int
	Per      time.Duration
	Burst    int
}

func (r Rate) interval() time.Duration { return r.Per / time.Duration(r.Requests) }

// mustValidate panics on a rate that cannot work, so a mistake fails at
// startup instead of rejecting every request.
func (r Rate) mustValidate(name string) {
	if name == "" || r.Requests < 1 || r.Per <= 0 || r.Burst < 1 || r.interval() <= 0 {
		panic(fmt.Sprintf("middleware: invalid rate limit %q: %+v", name, r))
	}
}

// RateLimiter limits requests in process memory with GCRA, the generic cell
// rate algorithm. Each key stores one time, its theoretical arrival time
// (TAT). A request moves the TAT forward by the emission interval and is
// allowed while the new TAT stays within interval*burst of now.
//
// Each instance has its own budget, so N instances allow up to N times the
// configured rate. Construct one at startup and register its middleware on
// routes.
type RateLimiter struct {
	mu        sync.Mutex
	tats      map[string]time.Time
	lastSweep time.Time
}

// NewRateLimiter creates an empty limiter.
func NewRateLimiter() *RateLimiter {
	return &RateLimiter{tats: make(map[string]time.Time)}
}

// rateLimitResult is the outcome of taking one request from a key's budget.
type rateLimitResult struct {
	allowed    bool
	remaining  int
	retryAfter time.Duration
}

// take applies one GCRA step to key at now.
func (l *RateLimiter) take(key string, rate Rate, now time.Time) rateLimitResult {
	interval := rate.interval()
	tolerance := interval * time.Duration(rate.Burst)

	l.mu.Lock()
	defer l.mu.Unlock()

	// Once a minute, drop keys whose budget is full again, which a missing
	// key also means.
	if now.Sub(l.lastSweep) >= time.Minute {
		for k, tat := range l.tats {
			if !tat.After(now) {
				delete(l.tats, k)
			}
		}
		l.lastSweep = now
	}

	tat := now
	if stored, ok := l.tats[key]; ok && stored.After(now) {
		tat = stored
	}
	next := tat.Add(interval)
	ahead := next.Sub(now)
	if ahead > tolerance {
		return rateLimitResult{retryAfter: ahead - tolerance}
	}
	l.tats[key] = next
	return rateLimitResult{allowed: true, remaining: int((tolerance - ahead) / interval)}
}

// PerIP limits each client IP, as c.RealIP reports it. name identifies the
// budget, such as "auth.login": routes with the same name share it.
func (l *RateLimiter) PerIP(name string, rate Rate) echo.MiddlewareFunc {
	return l.middleware(name, rate, (*echo.Context).RealIP, "X-RateLimit-")
}

// PerUser limits each authenticated user. Register it after RequireJWT.
func (l *RateLimiter) PerUser(name string, rate Rate) echo.MiddlewareFunc {
	return l.middleware(name, rate, UserID, "X-Private-RateLimit-")
}

func (l *RateLimiter) middleware(name string, rate Rate, identify func(*echo.Context) string, header string) echo.MiddlewareFunc {
	rate.mustValidate(name)
	limit := strconv.Itoa(rate.Burst)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			result := l.take(name+"\x00"+identify(c), rate, time.Now())
			headers := c.Response().Header()
			headers.Set(header+"Limit", limit)
			headers.Set(header+"Remaining", strconv.Itoa(result.remaining))
			if !result.allowed {
				return tooManyRequests(c, result)
			}
			return next(c)
		}
	}
}

// Check takes one request from identity's budget under name, for limits on
// request content that middleware cannot see, such as a login email. It
// returns HTTP 429 when the budget is spent. A nil RateLimiter allows
// everything.
func (l *RateLimiter) Check(c *echo.Context, name, identity string, rate Rate) error {
	if l == nil {
		return nil
	}
	rate.mustValidate(name)
	if result := l.take(name+"\x00"+identity, rate, time.Now()); !result.allowed {
		return tooManyRequests(c, result)
	}
	return nil
}

func tooManyRequests(c *echo.Context, result rateLimitResult) error {
	seconds := max(int64(math.Ceil(result.retryAfter.Seconds())), 1)
	c.Response().Header().Set("Retry-After", strconv.FormatInt(seconds, 10))
	return echo.NewHTTPError(http.StatusTooManyRequests, "Too many requests, retry later")
}
