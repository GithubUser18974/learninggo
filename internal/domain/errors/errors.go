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
	"sort"
	"strconv"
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
//
// A Violation deliberately carries no human-readable text. Wording and
// language are presentation concerns: the delivery layer turns Field, Code
// and Params into a message in the caller's language.
type Violation struct {
	// Field is the attribute that failed validation (for example "email").
	Field string
	// Code is a stable, machine-readable violation code (see Code* constants).
	Code string
	// Params holds the values a message needs, such as {"min": 12} for
	// TOO_SHORT. They are exposed to clients so a frontend that translates
	// codes itself never has to hardcode the limits. Nil when not needed.
	Params map[string]int
}

// Error implements the error interface. The text is for logs and
// developers, not for end users.
func (v *Violation) Error() string {
	if len(v.Params) == 0 {
		return v.Field + ": " + v.Code
	}
	keys := make([]string, 0, len(v.Params))
	for k := range v.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+strconv.Itoa(v.Params[k]))
	}
	return v.Field + ": " + v.Code + " (" + strings.Join(parts, ", ") + ")"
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
