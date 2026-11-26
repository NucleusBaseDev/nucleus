package pipeline

import (
	"errors"
	"fmt"
)

// Code is one of the AD-18 error codes. No other code is ever returned.
type Code string

const (
	CodeUnauthenticated Code = "unauthenticated"
	CodeNotFound        Code = "not_found"
	CodeForbidden       Code = "forbidden"
	CodeStaleRevision   Code = "stale_revision"
	CodeValidation      Code = "validation"
	CodeConflict        Code = "conflict"
	CodeLocked          Code = "locked"
	CodeNonAI           Code = "non_ai"
	CodeTrashed         Code = "trashed"
	CodeTooLarge        Code = "too_large"
	CodeRateLimited     Code = "rate_limited"
	CodeUnavailable     Code = "unavailable"
)

// Codes lists every AD-18 code.
var Codes = []Code{
	CodeUnauthenticated, CodeNotFound, CodeForbidden, CodeStaleRevision,
	CodeValidation, CodeConflict, CodeLocked, CodeNonAI, CodeTrashed,
	CodeTooLarge, CodeRateLimited, CodeUnavailable,
}

// Error is the AD-18 `{code, message, details}` error every adapter renders.
// Message is for logs and agents; the UI owns user-facing copy keyed by Code.
type Error struct {
	Code    Code           `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }

// Errorf builds an *Error with a formatted message.
func Errorf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// WithDetails returns a copy of e carrying details.
func (e *Error) WithDetails(details map[string]any) *Error {
	c := *e
	c.Details = details
	return &c
}

// AsError returns err as an *Error. Errors that are not *Error become
// `unavailable`, never a code outside the AD-18 set.
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Code: CodeUnavailable, Message: "internal error"}
}
