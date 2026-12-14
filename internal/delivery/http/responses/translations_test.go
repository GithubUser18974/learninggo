package responses

import (
	"errors"
	"strings"
	"testing"

	domainerrors "learninggo/internal/domain/errors"
	"learninggo/internal/domain/valueobjects"
	"learninggo/internal/shared/i18n"
)

// These tests make missing translations a build failure: adding an API
// error code or a new validation rule without its catalog entries fails CI
// instead of showing customers a raw key.

func TestEveryAPIErrorCodeIsTranslated(t *testing.T) {
	codes := []string{
		CodeValidationFailed, CodeMalformedJSON, CodeUnsupportedMediaType, CodePayloadTooLarge,
		CodeEmailAlreadyRegistered, CodeRateLimited, CodeNotFound, CodeMethodNotAllowed,
		CodeServiceUnavailable, CodeInternal,
	}
	bundle, err := i18n.NewBundle()
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range bundle.Supported() {
		loc := bundle.For(tag)
		for _, code := range codes {
			key := "error." + code
			if got := loc.Translate(nil, key); got == key {
				t.Errorf("%s: no translation for %s", tag, key)
			}
		}
	}
}

// TestEveryDomainViolationHasFieldSpecificText triggers every violation the
// value objects can produce and checks that each (field, code) pair has its
// own message in every language, so customers never get the generic text.
func TestEveryDomainViolationHasFieldSpecificText(t *testing.T) {
	validEmail, err := valueobjects.NewEmail("owner@example.com")
	if err != nil {
		t.Fatal(err)
	}
	attempts := []error{
		second(valueobjects.NewEmail("")),
		second(valueobjects.NewEmail("bad\xff")),
		second(valueobjects.NewEmail(strings.Repeat("a", 260) + "@x.com")),
		second(valueobjects.NewEmail("not-an-email")),
		second(valueobjects.NewPassword("", validEmail)),
		second(valueobjects.NewPassword("bad\xff-password", validEmail)),
		second(valueobjects.NewPassword("short", validEmail)),
		second(valueobjects.NewPassword(strings.Repeat("a", 200), validEmail)),
		second(valueobjects.NewPassword("owner@example.com", validEmail)),
		second(valueobjects.NewFullName("")),
		second(valueobjects.NewFullName("bad\xff")),
		second(valueobjects.NewFullName(strings.Repeat("a", 200))),
		second(valueobjects.NewFullName("a‮b")),
		second(valueobjects.NewCountryCode("")),
		second(valueobjects.NewCountryCode("ZZ")),
		second(valueobjects.NewLanguageTag("")),
		second(valueobjects.NewLanguageTag("und")),
	}

	bundle, err := i18n.NewBundle()
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range attempts {
		var v *domainerrors.Violation
		if !errors.As(err, &v) {
			t.Fatalf("expected a violation, got %v", err)
		}
		key := "violation." + v.Field + "." + v.Code
		for _, tag := range bundle.Supported() {
			msg := bundle.For(tag).Translate(v.Params, key)
			if msg == key {
				t.Errorf("%s: no translation for %s", tag, key)
			}
			if strings.Contains(msg, "{") {
				t.Errorf("%s: %s has an unfilled placeholder: %q", tag, key, msg)
			}
		}
	}
}

func second[T any](_ T, err error) error { return err }
