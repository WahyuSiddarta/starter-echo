package controller

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// Favicon acknowledges browser favicon requests without serving an icon.
func (*Controller) Favicon(c *echo.Context) error {
	return c.NoContent(http.StatusNoContent)
}
