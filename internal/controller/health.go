package controller

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// Health reports that the HTTP service is running.
func (*Controller) Health(c *echo.Context) error {
	return c.JSON(http.StatusOK, response{Status: statusOK, Data: map[string]string{"status": "ok"}})
}
