package valueobjects

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	domainerrors "learninggo/internal/domain/errors"
)

// Password policy limits, following NIST SP 800-63B §3.1.1.2:
//   - a minimum length is the main strength control; composition rules
//     ("must contain a digit and a symbol") are deliberately NOT imposed,
//   - at least 64 characters must be allowed, so passphrases work,
//   - an upper bound protects the server from hashing huge inputs.
const (
	MinPasswordLength = 12
	MaxPasswordLength = 128
)

// Password is a plaintext password that satisfies the password policy.
//
// SECURITY: a Password must only live in memory long enough to be hashed.
// It must never be logged, persisted, or returned to a client. String() is
// intentionally redacted so that an accidental %v or slog attribute cannot
// leak it; use Reveal() at the single point where it is handed to the hasher.
type Password struct {
	value string
}

// NewPassword validates a raw password against the policy.
//
// The password is normalized to Unicode NFKC before validation and hashing,
// as recommended by NIST SP 800-63B, so the same passphrase typed on
// different keyboards or operating systems produces the same bytes.
// IMPORTANT: the login flow MUST apply exactly the same normalization before
// verifying a password, or customers with non-ASCII passwords will be locked
// out. Surrounding whitespace is NOT trimmed: it is part of the secret.
//
// email is used to reject passwords that are simply the account's email
// address, which is one of the first guesses in a credential attack.
func NewPassword(raw string, email Email) (Password, error) {
	const field = "password"

	if raw == "" {
		return Password{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeRequired, Message: "password is required"}
	}
	if !utf8.ValidString(raw) {
		return Password{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeInvalidEncoding, Message: "password must be valid UTF-8"}
	}

	normalized := norm.NFKC.String(raw)
	length := utf8.RuneCountInString(normalized)
	if length < MinPasswordLength {
		return Password{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeTooShort, Message: "password must be at least 12 characters"}
	}
	if length > MaxPasswordLength {
		return Password{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeTooLong, Message: "password must be at most 128 characters"}
	}
	if email.String() != "" && strings.EqualFold(normalized, email.String()) {
		return Password{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeInvalidValue, Message: "password must not be the same as the email address"}
	}

	return Password{value: normalized}, nil
}

// Reveal returns the normalized plaintext. Call it only to hash the password.
func (p Password) Reveal() string {
	return p.value
}

// String returns a redacted placeholder so the secret cannot leak through
// formatting or logging.
func (p Password) String() string {
	return "[REDACTED]"
}
