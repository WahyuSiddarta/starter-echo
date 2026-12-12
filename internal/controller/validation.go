package controller

import (
	"errors"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
)

// fieldError is one failed field in a VALIDATION_FAILED response. Code is a
// stable identifier for clients; the rule's parameter, when it has one, is in
// the field named for it, such as min, max, length, or allowed.
type fieldError struct {
	Field   string   `json:"field"`
	Code    string   `json:"code"`
	Min     any      `json:"min,omitempty"`
	Max     any      `json:"max,omitempty"`
	Length  any      `json:"length,omitempty"`
	Allowed []string `json:"allowed,omitempty"`
}

// validationError turns validator failures into a 422 with stable field codes.
// Other errors pass through unchanged. Raw validator text never reaches the
// client.
func validationError(err error) error {
	var validationErrors validator.ValidationErrors
	if !errors.As(err, &validationErrors) {
		return err
	}
	fields := make([]fieldError, 0, len(validationErrors))
	for _, field := range validationErrors {
		fields = append(fields, toFieldError(field))
	}
	return &apiError{
		status:  http.StatusUnprocessableEntity,
		code:    "VALIDATION_FAILED",
		details: map[string]any{"fields": fields},
	}
}

// toFieldError maps a validator rule to its API code. Size rules mean a
// length for strings, slices, and maps, and a value for numbers: min=15 on a
// password is MIN_LENGTH with min 15, and gte=1 on an amount is MIN_VALUE
// with min 1. Add a case here when a request uses a new rule.
func toFieldError(field validator.FieldError) fieldError {
	result := fieldError{Field: field.Field()}
	param := field.Param()
	sized := isSized(field.Kind())
	number := func() any { return parseNumber(param, field.Kind()) }

	switch field.Tag() {
	case "required", "required_if", "required_unless", "required_with", "required_without":
		result.Code = "REQUIRED"
	case "email":
		result.Code = "INVALID_EMAIL"
	case "url", "http_url":
		result.Code = "INVALID_URL"
	case "uuid", "uuid4", "uuid7":
		result.Code = "INVALID_UUID"
	case "oneof":
		result.Code = "INVALID_CHOICE"
		result.Allowed = strings.Fields(param)
	case "len":
		result.Code = "INVALID_LENGTH"
		if !sized {
			result.Code = "INVALID_VALUE"
		}
		result.Length = number()
	case "min", "gte":
		result.Code = sizeCode(sized, "MIN_LENGTH", "MIN_VALUE")
		result.Min = number()
	case "max", "lte":
		result.Code = sizeCode(sized, "MAX_LENGTH", "MAX_VALUE")
		result.Max = number()
	case "gt":
		// gt and lt are exclusive bounds, so they get codes of their own.
		result.Code = sizeCode(sized, "MIN_LENGTH_EXCLUSIVE", "MIN_VALUE_EXCLUSIVE")
		result.Min = number()
	case "lt":
		result.Code = sizeCode(sized, "MAX_LENGTH_EXCLUSIVE", "MAX_VALUE_EXCLUSIVE")
		result.Max = number()
	default:
		result.Code = "INVALID"
	}
	return result
}

func sizeCode(sized bool, length, value string) string {
	if sized {
		return length
	}
	return value
}

func isSized(kind reflect.Kind) bool {
	switch kind {
	case reflect.String, reflect.Slice, reflect.Array, reflect.Map:
		return true
	}
	return false
}

// parseNumber returns the rule parameter as a JSON number: an integer for
// lengths and integer fields, a float for float fields. A parameter that is
// not a number, such as a duration, stays a string.
func parseNumber(param string, kind reflect.Kind) any {
	if kind == reflect.Float32 || kind == reflect.Float64 {
		if f, err := strconv.ParseFloat(param, 64); err == nil {
			return f
		}
		return param
	}
	if n, err := strconv.ParseInt(param, 10, 64); err == nil {
		return n
	}
	if n, err := strconv.ParseUint(param, 10, 64); err == nil {
		return n
	}
	return param
}
