package controller

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/labstack/echo/v5"

	"starter-echo/internal/helper"
)

// blacklistCleanupInterval spaces out the PostgreSQL blacklist cleanup jobs.
// Expired rows revoke nothing, so leaving them a while is harmless.
const blacklistCleanupInterval = time.Hour

// Logout revokes the refresh token in the body by adding its ID to the
// blacklist until it expires. The access token stays valid until its own
// expiry, at most 15 minutes, so the client deletes both. Logging out a
// token that is already revoked succeeds.
func (h *Controller) Logout(c *echo.Context) error {
	input, err := bindJSON[refreshRequest](c, maxAuthBody)
	if err != nil {
		return err
	}
	claims, err := h.tokens.ParseRefresh(input.RefreshToken)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid refresh token")
	}
	if err := h.models.RevokeRefreshToken(c.Request().Context(), claims.TokenID, claims.ExpiresAt); err != nil {
		return err
	}
	h.startBlacklistCleanup(c)
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, response{Status: statusOK, Data: nil})
}

// startBlacklistCleanup deletes expired PostgreSQL blacklist rows in the
// background, at most once per blacklistCleanupInterval per instance and
// never two at once. Redis entries expire by TTL instead.
func (h *Controller) startBlacklistCleanup(c *echo.Context) {
	if h.jobs == nil || h.models.UsesRedisBlacklist() || !h.blacklistCleanup.claim(blacklistCleanupInterval) {
		return
	}
	err := h.jobs.Start("delete expired blacklist entries", func(ctx context.Context) error {
		defer h.blacklistCleanup.release()
		// The margin covers the clock skew that token checks allow.
		return h.models.DeleteExpiredBlacklistEntries(ctx, helper.RefreshTokenTTL+time.Hour)
	})
	if err != nil {
		h.blacklistCleanup.release()
		c.Logger().WarnContext(c.Request().Context(), "blacklist cleanup not started", "error", err)
	}
}

// cleanupThrottle lets a job start at most once per interval, never while
// one is running.
type cleanupThrottle struct {
	running atomic.Bool
	// last is when the last job started, in Unix nanoseconds.
	last atomic.Int64
}

func (t *cleanupThrottle) claim(interval time.Duration) bool {
	now := time.Now().UnixNano()
	if now-t.last.Load() < int64(interval) || !t.running.CompareAndSwap(false, true) {
		return false
	}
	t.last.Store(now)
	return true
}

func (t *cleanupThrottle) release() { t.running.Store(false) }
