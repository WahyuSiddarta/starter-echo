package controller

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
)

// readyTimeout bounds the database check, so a hung connection fails the
// probe instead of holding it open.
const readyTimeout = 2 * time.Second

// Health reports that the HTTP service is running. It checks nothing else, so
// a database outage never makes an orchestrator restart healthy processes.
func (*Controller) Health(c *echo.Context) error {
	return c.JSON(http.StatusOK, response{Status: statusOK, Data: map[string]string{"status": "ok"}})
}

// Ready reports whether the service can handle requests: it pings the
// database and the refresh token blacklist store (Redis, when configured). A load balancer or orchestrator uses it to
// hold traffic until the service is ready, and to take it out of rotation
// while the database is unreachable.
func (h *Controller) Ready(c *echo.Context) error {
	if h.models != nil {
		ctx, cancel := context.WithTimeout(c.Request().Context(), readyTimeout)
		defer cancel()
		if err := h.models.Ping(ctx); err != nil {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "Database unavailable").Wrap(err)
		}
	}
	if h.blacklist != nil {
		ctx, cancel := context.WithTimeout(c.Request().Context(), readyTimeout)
		defer cancel()
		if err := h.blacklist.Ping(ctx); err != nil {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "Refresh token blacklist unavailable").Wrap(err)
		}
	}
	return c.JSON(http.StatusOK, response{Status: statusOK, Data: map[string]string{"status": "ok"}})
}
