// Package domain contains the core entities and business rules of the
// application. It must not depend on Fiber, HTTP, JSON or any storage
// technology.
package domain

import "errors"

// Sentinel errors used across the application. Callers must classify errors
// with errors.Is / errors.As, never by comparing error strings.
var (
	// ErrNotFound signals that a requested resource does not exist.
	ErrNotFound = errors.New("not found")
	// ErrAlreadyExists signals a uniqueness violation.
	ErrAlreadyExists = errors.New("already exists")
	// ErrConflict signals that the request is well-formed but cannot be
	// satisfied in the resource's current state: an illegal run transition, or
	// deleting a parent that still has children. It is distinct from
	// ErrAlreadyExists, which is specifically a uniqueness violation.
	ErrConflict = errors.New("conflict")
	// ErrInvalidInput signals that the caller supplied invalid data.
	ErrInvalidInput = errors.New("invalid input")
)

// ValidationError describes which field failed validation and why. It wraps
// ErrInvalidInput so that errors.Is(err, ErrInvalidInput) holds, while
// errors.As allows callers to recover the offending field.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

// Unwrap ties ValidationError to the ErrInvalidInput sentinel.
func (e *ValidationError) Unwrap() error { return ErrInvalidInput }

// newValidationError is a small constructor kept unexported: validation errors
// are produced by the domain, not by its callers.
func newValidationError(field, message string) *ValidationError {
	return &ValidationError{Field: field, Message: message}
}
