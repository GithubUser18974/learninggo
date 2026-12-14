package i18n

import (
	"context"
	"strings"
	"testing"

	"golang.org/x/text/language"
)

func newTestBundle(t *testing.T) *Bundle {
	t.Helper()
	b, err := NewBundle()
	if err != nil {
		t.Fatalf("embedded catalogs are invalid: %v", err)
	}
	return b
}

func TestEmbeddedCatalogsAreValidAndSupportEnglishAndArabic(t *testing.T) {
	b := newTestBundle(t)
	got := b.Supported()
	if len(got) != 2 || got[0] != language.English || got[1] != language.Arabic {
		t.Fatalf("supported = %v, want [en ar] with English first", got)
	}
}

func TestMatchAcceptLanguage(t *testing.T) {
	b := newTestBundle(t)
	tests := []struct {
		header string
		want   language.Tag
	}{
		{"", language.English},
		{"ar", language.Arabic},
		{"ar-EG", language.Arabic},
		{"ar-SA,ar;q=0.9,en;q=0.8", language.Arabic},
		{"en-GB", language.English},
		{"fr-FR,ar;q=0.5", language.Arabic},
		{"fr-FR,de;q=0.9", language.English}, // unsupported → fallback
		{"de;q=0.9,ar;q=0.1", language.Arabic},
		{"!!not a header!!", language.English},
		{strings.Repeat("ar,", 300), language.English}, // oversized → ignored
	}
	for _, tt := range tests {
		if got := b.Match(tt.header).Language(); got != tt.want {
			t.Errorf("Match(%q) = %v, want %v", tt.header, got, tt.want)
		}
	}
}

func TestForStoredPreference(t *testing.T) {
	b := newTestBundle(t)
	if got := b.For(language.MustParse("ar-EG")).Language(); got != language.Arabic {
		t.Fatalf("For(ar-EG) = %v", got)
	}
	if got := b.For(language.MustParse("ja")).Language(); got != language.English {
		t.Fatalf("For(ja) = %v, want fallback", got)
	}
}

func TestTranslatePlainAndFallbackKeys(t *testing.T) {
	en := newTestBundle(t).Match("en")
	if got := en.Translate(nil, "error.NOT_FOUND"); got != "The requested resource was not found." {
		t.Fatalf("got %q", got)
	}
	// A field without specific text falls back to the generic message.
	if got := en.Translate(nil, "violation.nickname.REQUIRED", "violation.REQUIRED"); got != "This field is required." {
		t.Fatalf("got %q", got)
	}
	// Unknown everywhere: the first key is returned rather than an empty string.
	if got := en.Translate(nil, "does.not.exist"); got != "does.not.exist" {
		t.Fatalf("got %q", got)
	}
}

func TestEnglishPlurals(t *testing.T) {
	en := newTestBundle(t).Match("en")
	key := "violation.password.TOO_SHORT"
	if got := en.Translate(map[string]int{"min": 1}, key); got != "Password must be at least 1 character." {
		t.Errorf("one: %q", got)
	}
	if got := en.Translate(map[string]int{"min": 12}, key); got != "Password must be at least 12 characters." {
		t.Errorf("other: %q", got)
	}
}

// Arabic has six plural categories; each count must use the right noun form
// and Arabic-Indic digits.
func TestArabicPlurals(t *testing.T) {
	ar := newTestBundle(t).Match("ar")
	key := "violation.password.TOO_SHORT"
	tests := []struct {
		n    int
		want string
	}{
		{1, "يجب ألا تقل كلمة المرور عن حرف واحد."},
		{2, "يجب ألا تقل كلمة المرور عن حرفين."},
		{5, "يجب ألا تقل كلمة المرور عن ٥ أحرف."},
		{12, "يجب ألا تقل كلمة المرور عن ١٢ حرفًا."},
		{100, "يجب ألا تقل كلمة المرور عن ١٠٠ حرف."},
		{128, "يجب ألا تقل كلمة المرور عن ١٢٨ حرفًا."},
	}
	for _, tt := range tests {
		if got := ar.Translate(map[string]int{"min": tt.n}, key); got != tt.want {
			t.Errorf("n=%d: got %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestNilLocalizerIsSafe(t *testing.T) {
	var l *Localizer
	if got := l.Translate(nil, "error.NOT_FOUND"); got != "error.NOT_FOUND" {
		t.Fatalf("got %q", got)
	}
	if l.Language() != FallbackLanguage {
		t.Fatal("nil localizer must report the fallback language")
	}
	if FromContext(context.Background()) != nil {
		t.Fatal("empty context must yield nil")
	}
}

func TestValidateRejectsBrokenCatalogs(t *testing.T) {
	plain := func(s string) entry { return entry{text: s} }
	base := catalog{"a": plain("A {x}"), "b": plain("B")}

	tests := []struct {
		name string
		ar   catalog
		want string
	}{
		{"missing key", catalog{"a": plain("ا {x}")}, `missing key "b"`},
		{"extra key", catalog{"a": plain("ا {x}"), "b": plain("ب"), "c": plain("ج")}, `key "c" does not exist`},
		{"unknown placeholder", catalog{"a": plain("ا {y}"), "b": plain("ب")}, "placeholder {y}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Bundle{catalogs: map[language.Tag]catalog{language.English: base, language.Arabic: tt.ar}}
			err := b.validate()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestParseCatalogRejectsMalformedPlurals(t *testing.T) {
	tests := map[string]string{
		"no other form": `{"k": {"count": "n", "one": "x"}}`,
		"no count":      `{"k": {"one": "x", "other": "y"}}`,
		"unknown form":  `{"k": {"count": "n", "lots": "x", "other": "y"}}`,
		"empty string":  `{"k": ""}`,
		"wrong type":    `{"k": 5}`,
	}
	for name, raw := range tests {
		if _, err := parseCatalog([]byte(raw)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
