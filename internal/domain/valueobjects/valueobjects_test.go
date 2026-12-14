package valueobjects

import (
	"errors"
	"strings"
	"testing"

	domainerrors "learninggo/internal/domain/errors"
)

// violationCode returns the Violation code of err, or "" if err is nil.
func violationCode(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var v *domainerrors.Violation
	if !errors.As(err, &v) {
		t.Fatalf("error %v is not a *Violation", err)
	}
	return v.Code
}

func TestNewEmail(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		want     string
		wantCode string
	}{
		{"valid", "user@example.com", "user@example.com", ""},
		{"trims and lower-cases", "  User.Name+Tag@Example.COM ", "user.name+tag@example.com", ""},
		{"subdomain", "a@mail.example.co.uk", "a@mail.example.co.uk", ""},
		{"empty", "", "", domainerrors.CodeRequired},
		{"whitespace only", "   ", "", domainerrors.CodeRequired},
		{"missing at", "user.example.com", "", domainerrors.CodeInvalidFormat},
		{"missing local part", "@example.com", "", domainerrors.CodeInvalidFormat},
		{"display name", "User <user@example.com>", "", domainerrors.CodeInvalidFormat},
		{"no dot in domain", "user@localhost", "", domainerrors.CodeInvalidFormat},
		{"trailing dot domain", "user@example.", "", domainerrors.CodeInvalidFormat},
		{"double dot domain", "user@example..com", "", domainerrors.CodeInvalidFormat},
		{"two at signs", "a@b@example.com", "", domainerrors.CodeInvalidFormat},
		{"too long", strings.Repeat("a", 250) + "@x.com", "", domainerrors.CodeTooLong},
		{"invalid utf8", "us\xffer@example.com", "", domainerrors.CodeInvalidEncoding},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewEmail(tt.in)
			if code := violationCode(t, err); code != tt.wantCode {
				t.Fatalf("code = %q, want %q (err %v)", code, tt.wantCode, err)
			}
			if got.String() != tt.want {
				t.Fatalf("value = %q, want %q", got.String(), tt.want)
			}
		})
	}
}

func TestNewPassword(t *testing.T) {
	email, err := NewEmail("owner@example.com")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		in       string
		wantCode string
	}{
		{"valid passphrase", "correct horse battery", ""},
		{"exactly min length", strings.Repeat("a", MinPasswordLength), ""},
		{"exactly max length", strings.Repeat("a", MaxPasswordLength), ""},
		{"multibyte counted as characters", strings.Repeat("ب", MinPasswordLength), ""},
		{"empty", "", domainerrors.CodeRequired},
		{"too short", strings.Repeat("a", MinPasswordLength-1), domainerrors.CodeTooShort},
		{"too long", strings.Repeat("a", MaxPasswordLength+1), domainerrors.CodeTooLong},
		{"same as email", "Owner@Example.com", domainerrors.CodeInvalidValue},
		{"invalid utf8", "abcdefghijk\xff", domainerrors.CodeInvalidEncoding},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewPassword(tt.in, email)
			if code := violationCode(t, err); code != tt.wantCode {
				t.Fatalf("code = %q, want %q (err %v)", code, tt.wantCode, err)
			}
		})
	}
}

func TestPasswordIsNFKCNormalizedAndRedacted(t *testing.T) {
	// U+FB01 (ﬁ ligature) normalizes to "fi" under NFKC.
	p, err := NewPassword("ﬁrst-long-secret", Email{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Reveal() != "first-long-secret" {
		t.Fatalf("Reveal() = %q, want NFKC-normalized value", p.Reveal())
	}
	if p.String() != "[REDACTED]" {
		t.Fatalf("String() = %q, must be redacted", p.String())
	}
}

func TestPasswordKeepsSurroundingWhitespace(t *testing.T) {
	p, err := NewPassword("  spaced secret  ", Email{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Reveal() != "  spaced secret  " {
		t.Fatalf("whitespace must be preserved, got %q", p.Reveal())
	}
}

func TestNewFullName(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		want     string
		wantCode string
	}{
		{"latin", "Jane Doe", "Jane Doe", ""},
		{"arabic", "محمد العربي", "محمد العربي", ""},
		{"cjk single name", "山田太郎", "山田太郎", ""},
		{"collapses whitespace", "  Jane \t  Doe ", "Jane Doe", ""},
		{"NFC normalizes", "José", "José", ""},
		{"max length", strings.Repeat("a", MaxFullNameLength), strings.Repeat("a", MaxFullNameLength), ""},
		{"empty", "", "", domainerrors.CodeRequired},
		{"blank", " \n\t ", "", domainerrors.CodeRequired},
		{"too long", strings.Repeat("a", MaxFullNameLength+1), "", domainerrors.CodeTooLong},
		{"control char", "Jane\x00Doe", "", domainerrors.CodeInvalidValue},
		{"bidi override", "Jane‮Doe", "", domainerrors.CodeInvalidValue},
		{"invalid utf8", "Jane\xffDoe", "", domainerrors.CodeInvalidEncoding},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewFullName(tt.in)
			if code := violationCode(t, err); code != tt.wantCode {
				t.Fatalf("code = %q, want %q (err %v)", code, tt.wantCode, err)
			}
			if got.String() != tt.want {
				t.Fatalf("value = %q, want %q", got.String(), tt.want)
			}
		})
	}
}

func TestNewCountryCode(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		want     string
		wantCode string
	}{
		{"egypt", "EG", "EG", ""},
		{"lower case normalized", " de ", "DE", ""},
		{"united states", "US", "US", ""},
		{"empty", "", "", domainerrors.CodeRequired},
		{"alpha-3", "EGY", "", domainerrors.CodeInvalidValue},
		{"numeric", "818", "", domainerrors.CodeInvalidValue},
		{"unknown region", "ZZ", "", domainerrors.CodeInvalidValue},
		{"macro region EU", "EU", "", domainerrors.CodeInvalidValue},
		{"unassigned", "XQ", "", domainerrors.CodeInvalidValue},
		{"non letters", "1A", "", domainerrors.CodeInvalidValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewCountryCode(tt.in)
			if code := violationCode(t, err); code != tt.wantCode {
				t.Fatalf("code = %q, want %q (err %v)", code, tt.wantCode, err)
			}
			if got.String() != tt.want {
				t.Fatalf("value = %q, want %q", got.String(), tt.want)
			}
		})
	}
}

func TestNewLanguageTag(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		want     string
		wantCode string
	}{
		{"language only", "ar", "ar", ""},
		{"language and region", "ar-EG", "ar-EG", ""},
		{"canonicalizes case", "EN-gb", "en-GB", ""},
		{"script", "zh-Hant-TW", "zh-Hant-TW", ""},
		{"empty", "", "", domainerrors.CodeRequired},
		{"undetermined", "und", "", domainerrors.CodeInvalidValue},
		{"garbage", "not a tag", "", domainerrors.CodeInvalidValue},
		{"too long", strings.Repeat("a", 36), "", domainerrors.CodeInvalidValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewLanguageTag(tt.in)
			if code := violationCode(t, err); code != tt.wantCode {
				t.Fatalf("code = %q, want %q (err %v)", code, tt.wantCode, err)
			}
			if got.String() != tt.want {
				t.Fatalf("value = %q, want %q", got.String(), tt.want)
			}
		})
	}
}
