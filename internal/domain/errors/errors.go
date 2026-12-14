// Package domainerrors defines the business errors produced by the domain
// layer. These errors are transport-agnostic: the delivery layer decides how
// each one is presented to clients (HTTP status, error code, message).
//
// The directory is named "errors" to follow the project layout, but the
// package is named domainerrors so it can be imported next to the standard
// library errors package without aliasing.
package domainerrors

import (
	"errors"
	"strings"
)

// ErrEmailAlreadyRegistered is returned when a registration attempt uses an
// email address that already belongs to an existing customer account.
var ErrEmailAlreadyRegistered = errors.New("email already registered")

// Stable violation codes. Clients may rely on these values, so they must not
// be renamed once published.
const (
	CodeRequired        = "REQUIRED"
	CodeInvalidFormat   = "INVALID_FORMAT"
	CodeTooShort        = "TOO_SHORT"
	CodeTooLong         = "TOO_LONG"
	CodeInvalidValue    = "INVALID_VALUE"
	CodeInvalidEncoding = "INVALID_ENCODING"
)

// Violation describes a single business-rule violation on one attribute.
// It implements error so value-object constructors can return it directly.
type Violation struct {
	// Field is the attribute that failed validation (for example "email").
	Field string
	// Code is a stable, machine-readable violation code (see Code* constants).
	Code string
	// Message is a human-readable explanation that is safe to show to clients.
	Message string
}

// Error implements the error interface.
func (v *Violation) Error() string {
	return v.Field + ": " + v.Message
}

// ValidationError aggregates every violation found while validating a
// command, so clients can fix all problems in a single round trip.
type ValidationError struct {
	Violations []*Violation
}

// Error implements the error interface.
func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Violations))
	for _, v := range e.Violations {
		parts = append(parts, v.Error())
	}
	return "validation failed: " + strings.Join(parts, "; ")
}
