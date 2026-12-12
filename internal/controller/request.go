package controller

import (
	"errors"
	"mime"
	"net/http"

	"github.com/labstack/echo/v5"
)

// normalizer is implemented by request types that clean their input, such as
// trimming spaces, before validation.
type normalizer interface {
	normalize()
}

// bindJSON reads a JSON request body of at most limit bytes into a T, then
// validates it. It returns 415 for a non-JSON content type, 413 for an
// over-limit body, 400 for malformed JSON or mismatched types, and 422 with
// stable field codes for validation failures. If *T implements normalize, it
// runs between decoding and validation.
func bindJSON[T any](c *echo.Context, limit int64) (T, error) {
	var input T
	request := c.Request()
	mediaType, _, err := mime.ParseMediaType(request.Header.Get(echo.HeaderContentType))
	if err != nil || mediaType != echo.MIMEApplicationJSON {
		return input, echo.ErrUnsupportedMediaType
	}
	request.Body = http.MaxBytesReader(c.Response(), request.Body, limit)
	if err := c.Echo().JSONSerializer.Deserialize(c, &input); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return input, echo.ErrStatusRequestEntityTooLarge
		}
		return input, echo.NewHTTPError(http.StatusBadRequest, "Invalid JSON body")
	}
	if n, ok := any(&input).(normalizer); ok {
		n.normalize()
	}
	if err := c.Validate(&input); err != nil {
		return input, validationError(err)
	}
	return input, nil
}
