// Package fault carries errors whose message is meant for the user.
package fault

import (
	"fmt"
	"net/http"
)

// Error is reported to the client as is, with its HTTP status.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

// Bad is a problem with what the client sent.
func Bad(format string, args ...any) *Error { return With(http.StatusBadRequest, format, args...) }

// NotFound names something that does not exist.
func NotFound(message string) *Error { return With(http.StatusNotFound, "%s", message) }

// Conflict is a request that is valid but not possible right now.
func Conflict(message string) *Error { return With(http.StatusConflict, "%s", message) }

// With is an error with a chosen status.
func With(status int, format string, args ...any) *Error {
	if len(args) > 0 {
		format = fmt.Sprintf(format, args...)
	}
	return &Error{Status: status, Message: format}
}
