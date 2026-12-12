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

// Ready checks the configured PostgreSQL and Redis connections so a load
// balancer can hold traffic while a dependency is unreachable. Once shutdown
// starts, it reports 503 so the load balancer stops routing here.
func (h *Controller) Ready(c *echo.Context) error {
	if h.draining.Load() {
		return echo.NewHTTPError(http.StatusServiceUnavailable, "Shutting down")
	}
	if h.models != nil {
		dbCtx, cancelDB := context.WithTimeout(c.Request().Context(), readyTimeout)
		defer cancelDB()
		if err := h.models.Ping(dbCtx); err != nil {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "Database unavailable").Wrap(err)
		}
		redisCtx, cancelRedis := context.WithTimeout(c.Request().Context(), readyTimeout)
		defer cancelRedis()
		if err := h.models.PingRedis(redisCtx); err != nil {
			return echo.NewHTTPError(http.StatusServiceUnavailable, "Redis unavailable").Wrap(err)
		}
	}
	return c.JSON(http.StatusOK, response{Status: statusOK, Data: map[string]string{"status": "ok"}})
}
