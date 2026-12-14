// Package valueobjects contains immutable, self-validating domain values.
// A value object can only be obtained through its constructor, which
// guarantees that every instance in the system satisfies its invariants.
package valueobjects

import (
	"net/mail"
	"strings"
	"unicode/utf8"

	domainerrors "learninggo/internal/domain/errors"
)

// maxEmailLength is the maximum length of a forward-path address in SMTP
// (RFC 5321 §4.5.3.1.3 limits the path to 256 octets including the angle
// brackets, which leaves 254 for the address itself).
const maxEmailLength = 254

// Email is a validated, normalized email address.
//
// Normalization: surrounding whitespace is removed and the whole address is
// lower-cased. RFC 5321 allows case-sensitive local parts, but virtually no
// mailbox provider uses them, and treating addresses case-insensitively
// prevents the same person from registering "A@x.com" and "a@x.com" as two
// different accounts. The database enforces uniqueness on this normalized
// form.
type Email struct {
	value string
}

// NewEmail validates and normalizes a raw email address.
//
// Only a bare address is accepted ("user@example.com"); display-name forms
// such as "User <user@example.com>" are rejected so that the stored value is
// always exactly what the customer typed, minus whitespace and case.
func NewEmail(raw string) (Email, error) {
	const field = "email"

	// Check encoding before normalizing: strings.ToLower silently replaces
	// invalid bytes with U+FFFD, which would hide the problem.
	if !utf8.ValidString(raw) {
		return Email{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeInvalidEncoding, Message: "email must be valid UTF-8"}
	}
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" {
		return Email{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeRequired, Message: "email is required"}
	}
	if len(normalized) > maxEmailLength {
		return Email{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeTooLong, Message: "email must be at most 254 bytes"}
	}

	// net/mail implements the RFC 5322 address grammar. Requiring the parsed
	// address to equal the input rejects display names, comments and other
	// constructs that would make the stored value ambiguous.
	parsed, err := mail.ParseAddress(normalized)
	if err != nil || parsed.Address != normalized || parsed.Name != "" {
		return Email{}, invalidEmail()
	}

	// RFC 5322 accepts addresses such as "user@localhost". A customer account
	// must be reachable on the public internet, so require a dotted domain
	// whose labels are non-empty.
	at := strings.LastIndexByte(normalized, '@')
	domain := normalized[at+1:]
	if !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") || strings.Contains(domain, "..") {
		return Email{}, invalidEmail()
	}

	return Email{value: normalized}, nil
}

// String returns the normalized address.
func (e Email) String() string {
	return e.value
}

func invalidEmail() *domainerrors.Violation {
	return &domainerrors.Violation{Field: "email", Code: domainerrors.CodeInvalidFormat, Message: "email must be a valid address such as name@example.com"}
}
