// Package domain holds the business entities and the application's typed errors. It has
// no dependency on transport, storage or configuration: every other package may import it,
// and it imports none of them.
//
// This file defines the typed errors. Each one carries the HTTP status and the stable
// error code the API returns, so handlers never decide them.
package domain

import (
	"errors"
	"fmt"
	"net/http"
)

// Stable error codes returned to clients.
const (
	CodeValidation             = "VALIDATION_FAILED"
	CodeNotFound               = "NOT_FOUND"
	CodeConflict               = "CONFLICT"
	CodeUnauthenticated        = "UNAUTHENTICATED"
	CodeForbidden              = "FORBIDDEN"
	CodeInvalidCredentials     = "INVALID_CREDENTIALS"
	CodeAccountLocked          = "ACCOUNT_LOCKED"
	CodePasswordChangeRequired = "PASSWORD_CHANGE_REQUIRED"
	CodeWeakPassword           = "WEAK_PASSWORD"
	CodeRateLimited            = "RATE_LIMITED"
	CodeInsufficientStock      = "INSUFFICIENT_STOCK"
	CodeInactiveReference      = "INACTIVE_REFERENCE"
	CodeInternal               = "INTERNAL"
)

// Error is an error the API can return as-is.
type Error struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
	cause   error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.cause }

// WithDetails returns a copy of e with details attached.
func (e *Error) WithDetails(details map[string]any) *Error {
	c := *e
	c.Details = details
	return &c
}

// AsError returns the *Error inside err, if any.
func AsError(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// NewError builds an Error.
func NewError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// Validation reports invalid input; fields maps a field name to what is wrong with it.
func Validation(message string, fields map[string]string) *Error {
	e := NewError(http.StatusBadRequest, CodeValidation, message)
	if len(fields) > 0 {
		d := make(map[string]any, len(fields))
		for k, v := range fields {
			d[k] = v
		}
		e.Details = map[string]any{"fields": d}
	}
	return e
}

// NotFound reports a missing entity.
func NotFound(entity string) *Error {
	return NewError(http.StatusNotFound, CodeNotFound, entity+" not found")
}

// Conflict reports a state conflict such as a duplicate name.
func Conflict(message string) *Error {
	return NewError(http.StatusConflict, CodeConflict, message)
}

// Unauthenticated reports a missing or invalid credential.
func Unauthenticated(message string) *Error {
	return NewError(http.StatusUnauthorized, CodeUnauthenticated, message)
}

// Forbidden reports an authenticated caller who may not do this.
func Forbidden(message string) *Error {
	return NewError(http.StatusForbidden, CodeForbidden, message)
}

// Internal wraps an unexpected error. Its cause is logged, never returned to clients.
func Internal(cause error) *Error {
	return &Error{Status: http.StatusInternalServerError, Code: CodeInternal, Message: "internal error", cause: cause}
}

// InactiveReference reports a reference to a deactivated item, type or box.
func InactiveReference(message string) *Error {
	return NewError(http.StatusConflict, CodeInactiveReference, message)
}

// Unauthorized and friends that more than one package returns.
var (
	// ErrPasswordChangeRequired is returned when a token may only change the password.
	ErrPasswordChangeRequired = NewError(http.StatusForbidden, CodePasswordChangeRequired, "you must change your password first")
	// ErrRateLimited is returned when a client sends too many requests.
	ErrRateLimited = NewError(http.StatusTooManyRequests, CodeRateLimited, "too many requests; slow down")
)

// NotFoundError is what a repository returns for a missing row. It names the entity so a
// service can turn it into the API's not-found error without knowing the query.
type NotFoundError struct{ Entity string }

// Error implements error.
func (e NotFoundError) Error() string { return e.Entity + " not found" }

// Rows that more than one package looks for by value.
var (
	// ErrUserNotFound is returned for a missing user.
	ErrUserNotFound = NotFoundError{Entity: "user"}
	// ErrEntryNotFound is returned for a missing entry.
	ErrEntryNotFound = NotFoundError{Entity: "entry"}
)
