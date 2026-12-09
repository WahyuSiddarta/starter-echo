package controller

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"
	echomiddleware "github.com/labstack/echo/v5/middleware"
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
	_, recovered := err.(*echomiddleware.PanicStackError)
	httpStatusErr := err
	if recovered {
		httpStatusErr = echo.ErrInternalServerError
	}
	resp, code := echo.ResolveResponseStatus(c.Response(), httpStatusErr)
	if resp != nil && resp.Committed {
		return
	}

	result := response{Status: statusErr, Message: http.StatusText(code)}
	var httpErr *echo.HTTPError
	switch {
	case recovered:
		result.Data = map[string]string{"code": "PANIC_RECOVERED"}
	case code < http.StatusInternalServerError && errors.As(err, &httpErr) && httpErr.Message != "":
		result.Message = httpErr.Message
	}

	headers := c.Response().Header()
	headers.Del(echo.HeaderContentEncoding)
	headers.Del(echo.HeaderContentLength)
	headers.Del(echo.HeaderContentDisposition)

	var writeErr error
	if c.Request().Method == http.MethodHead {
		writeErr = c.NoContent(code)
	} else {
		writeErr = c.JSON(code, result)
	}
	if writeErr != nil {
		c.Logger().ErrorContext(c.Request().Context(), "failed to write error response", "error", writeErr)
	}
}
