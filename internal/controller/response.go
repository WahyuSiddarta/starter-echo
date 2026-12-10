package controller

import (
	"errors"
	"maps"
	"net/http"

	"github.com/labstack/echo/v5"
	echomiddleware "github.com/labstack/echo/v5/middleware"

	"starter-echo/internal/helper"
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

// apiError is a client error with a stable code for clients to branch on, and
// optional details that HandleHTTPError adds to the response's data. Return it
// from handlers instead of writing an error response directly.
type apiError struct {
	status  int
	code    string
	details map[string]any
}

func (e *apiError) Error() string { return e.code }

// StatusCode lets Echo resolve the HTTP status from the error.
func (e *apiError) StatusCode() int { return e.status }

// HandleHTTPError writes the standard API error response. Every error response,
// including validation failures, goes through it.
func HandleHTTPError(c *echo.Context, err error) {
	_, recovered := err.(*echomiddleware.PanicStackError)
	httpStatusErr := err
	switch {
	case recovered:
		httpStatusErr = echo.ErrInternalServerError
	case helper.ClientClosed(c.Request().Context(), err):
		err = echo.NewHTTPError(helper.StatusClientClosedRequest, "Client Closed Request")
		httpStatusErr = err
	}
	resp, code := echo.ResolveResponseStatus(c.Response(), httpStatusErr)
	if resp != nil && resp.Committed {
		return
	}

	result := response{Status: statusErr, Message: http.StatusText(code)}
	var httpErr *echo.HTTPError
	var apiErr *apiError
	switch {
	case recovered:
		result.Data = map[string]string{"code": "PANIC_RECOVERED"}
	case code < http.StatusInternalServerError && errors.As(err, &apiErr):
		data := map[string]any{"code": apiErr.code}
		maps.Copy(data, apiErr.details)
		result.Data = data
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
