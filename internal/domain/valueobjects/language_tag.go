package valueobjects

import (
	"strings"

	"golang.org/x/text/language"

	domainerrors "learninggo/internal/domain/errors"
)

// maxLanguageTagLength bounds the stored tag. RFC 5646 §4.4.1 recommends
// supporting at least 35 characters; real-world tags are far shorter.
const maxLanguageTagLength = 35

// LanguageTag is the customer's preferred language as a canonical BCP 47 tag
// (e.g. "ar", "ar-EG", "en-GB", "zh-Hant-TW"). It selects the language used
// for content, emails and notifications.
type LanguageTag struct {
	value string
}

// NewLanguageTag validates a BCP 47 language tag and returns it in canonical
// form, so "EN-gb" and "en-GB" are stored identically.
//
// The undetermined tag "und" is rejected because it does not express a
// preference. Whether the platform actually has content in the language is a
// separate concern: callers fall back to a market default when it does not.
func NewLanguageTag(raw string) (LanguageTag, error) {
	const field = "language"

	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return LanguageTag{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeRequired, Message: "language is required"}
	}
	if len(trimmed) > maxLanguageTagLength {
		return LanguageTag{}, invalidLanguage()
	}

	tag, err := language.Parse(trimmed)
	if err != nil || tag == language.Und {
		return LanguageTag{}, invalidLanguage()
	}

	canonical := tag.String()
	if len(canonical) > maxLanguageTagLength {
		return LanguageTag{}, invalidLanguage()
	}

	return LanguageTag{value: canonical}, nil
}

// String returns the canonical BCP 47 tag.
func (l LanguageTag) String() string {
	return l.value
}

func invalidLanguage() *domainerrors.Violation {
	return &domainerrors.Violation{Field: "language", Code: domainerrors.CodeInvalidValue, Message: "language must be a BCP 47 language tag such as ar, ar-EG or en-GB"}
}
