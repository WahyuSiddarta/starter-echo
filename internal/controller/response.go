package controller

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"
)

type responseStatus string

const (
	statusOK   responseStatus = "OK"
	statusErr  responseStatus = "ERR"
	statusWarn responseStatus = "WARN"
)

type response struct {
	Status  responseStatus `json:"status"`
	Data    any            `json:"data"`
	Message string         `json:"message,omitempty"`
}

// HandleHTTPError writes the standard API error response.
func HandleHTTPError(c *echo.Context, err error) {
	resp, code := echo.ResolveResponseStatus(c.Response(), err)
	if resp != nil && resp.Committed {
		return
	}

	message := http.StatusText(code)
	var httpErr *echo.HTTPError
	if code < http.StatusInternalServerError && errors.As(err, &httpErr) && httpErr.Message != "" {
		message = httpErr.Message
	}

	headers := c.Response().Header()
	headers.Del(echo.HeaderContentEncoding)
	headers.Del(echo.HeaderContentLength)
	headers.Del(echo.HeaderContentDisposition)

	var writeErr error
	if c.Request().Method == http.MethodHead {
		writeErr = c.NoContent(code)
	} else {
		writeErr = c.JSON(code, response{Status: statusErr, Message: message})
	}
	if writeErr != nil {
		c.Logger().ErrorContext(c.Request().Context(), "failed to write error response", "error", writeErr)
	}
}
