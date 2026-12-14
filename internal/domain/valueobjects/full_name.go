package valueobjects

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	domainerrors "learninggo/internal/domain/errors"
)

// MaxFullNameLength is the maximum number of characters (Unicode code points)
// in a customer's full name. It matches the database column length.
const MaxFullNameLength = 100

// FullName is a customer's name as they want it displayed.
//
// Names are deliberately NOT split into first/last name and NOT restricted
// to Latin letters: name structure varies across markets (single names,
// patronymics, family-name-first orders, Arabic, CJK and other scripts).
type FullName struct {
	value string
}

// NewFullName validates and normalizes a full name.
//
// Normalization: Unicode NFC (so visually identical names compare equal),
// trimmed, and internal runs of whitespace collapsed to a single space.
// Control and format characters are rejected because they can be used to
// spoof how a name is rendered (for example bidi overrides).
func NewFullName(raw string) (FullName, error) {
	const field = "full_name"

	if !utf8.ValidString(raw) {
		return FullName{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeInvalidEncoding, Message: "full name must be valid UTF-8"}
	}

	normalized := strings.Join(strings.Fields(norm.NFC.String(raw)), " ")
	if normalized == "" {
		return FullName{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeRequired, Message: "full name is required"}
	}
	if utf8.RuneCountInString(normalized) > MaxFullNameLength {
		return FullName{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeTooLong, Message: "full name must be at most 100 characters"}
	}
	for _, r := range normalized {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return FullName{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeInvalidValue, Message: "full name contains characters that are not allowed"}
		}
	}

	return FullName{value: normalized}, nil
}

// String returns the normalized name.
func (n FullName) String() string {
	return n.value
}
