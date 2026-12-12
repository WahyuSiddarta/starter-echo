package controller

import (
	"sync/atomic"

	"starter-echo/internal/background"
	"starter-echo/internal/helper"
	"starter-echo/internal/middleware"
	"starter-echo/internal/model"
)

// Dependencies are the shared services the controller's handlers use.
type Dependencies struct {
	Models *model.Models
	Tokens *helper.Tokens
	// Pepper is the secret key mixed into every password hash; auth routes
	// need it.
	Pepper []byte
	// RateLimits applies limits that depend on request content, such as the
	// per-email login limit. Nil disables them.
	RateLimits *middleware.RateLimiter
	// Jobs runs detached work, such as deleting expired blacklist rows
	// after logouts. Nil skips that work.
	Jobs *background.Runner
}

// Controller holds the dependencies shared by the application's HTTP handlers.
type Controller struct {
	models     *model.Models
	tokens     *helper.Tokens
	pepper     []byte
	rateLimits *middleware.RateLimiter
	jobs       *background.Runner
	hashSlots  chan struct{}
	draining   atomic.Bool
	// blacklistCleanup throttles the PostgreSQL blacklist cleanup job.
	blacklistCleanup cleanupThrottle
}

// New creates the shared controller at startup.
func New(deps Dependencies) *Controller {
	return &Controller{
		models:     deps.Models,
		tokens:     deps.Tokens,
		pepper:     deps.Pepper,
		rateLimits: deps.RateLimits,
		jobs:       deps.Jobs,
		hashSlots:  make(chan struct{}, hashSlotCount()),
	}
}

// Drain makes GET /ready report 503 from now on, so load balancers stop
// sending new requests before shutdown closes the listener.
func (h *Controller) Drain() {
	h.draining.Store(true)
}
