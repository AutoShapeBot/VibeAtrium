package platform

import (
	"errors"
	"net/http"
)

// Error is a domain error that maps directly to an HTTP status and API error code.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func BadRequest(msg string) error { return &Error{http.StatusBadRequest, "bad_request", msg} }
func Unauthorized(msg string) error { return &Error{http.StatusUnauthorized, "unauthorized", msg} }
func Forbidden(msg string) error { return &Error{http.StatusForbidden, "forbidden", msg} }
func NotFound(msg string) error { return &Error{http.StatusNotFound, "not_found", msg} }
func Conflict(msg string) error { return &Error{http.StatusConflict, "conflict", msg} }
func Validation(msg string) error { return &Error{http.StatusUnprocessableEntity, "validation_error", msg} }

// AsError extracts a platform.Error from err.
func AsError(err error) (*Error, bool) {
	var pe *Error
	if errors.As(err, &pe) {
		return pe, true
	}
	return nil, false
}
