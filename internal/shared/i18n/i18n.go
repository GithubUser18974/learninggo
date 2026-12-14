// Package i18n translates user-facing messages into the caller's language.
//
// Messages live in JSON catalogs, one file per language in locales/, embedded
// into the binary at build time. A catalog maps a message key to either a
// plain string, or a plural message that picks a form from the CLDR plural
// category of one numeric parameter (English needs "one" and "other"; Arabic
// uses zero, one, two, few, many and other):
//
//	"error.NOT_FOUND": "The requested resource was not found.",
//	"violation.password.TOO_SHORT": {
//	  "count": "min",
//	  "one":   "Password must be at least {min} character.",
//	  "other": "Password must be at least {min} characters."
//	}
//
// Placeholders such as {min} are replaced by parameter values formatted with
// the language's number conventions (Arabic uses Arabic-Indic digits).
//
// Catalogs are validated when the Bundle is created: every language must
// define exactly the keys of the fallback language (English), every plural
// message needs an "other" form, and translations may only use placeholders
// that the English message uses. A broken catalog therefore stops the
// application at startup instead of showing a raw key to a customer.
package i18n

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// localeFiles holds the catalogs. A package-level variable is required by
// go:embed; it is read-only after initialization.
//
//go:embed locales/*.json
var localeFiles embed.FS

// FallbackLanguage is used when the caller accepts none of the supported
// languages. Its catalog is the reference every other catalog must match.
var FallbackLanguage = language.English

// maxAcceptLanguageLength bounds the header we are willing to parse. Real
// browser headers are well under 200 bytes; parsing is skipped above this.
const maxAcceptLanguageLength = 512

var placeholderPattern = regexp.MustCompile(`\{([a-zA-Z0-9_]+)\}`)

// pluralForms maps catalog form names to CLDR plural categories.
var pluralForms = map[string]plural.Form{
	"zero":  plural.Zero,
	"one":   plural.One,
	"two":   plural.Two,
	"few":   plural.Few,
	"many":  plural.Many,
	"other": plural.Other,
}

// entry is one translated message.
type entry struct {
	// text is set for plain messages.
	text string
	// countParam names the parameter that selects the plural form; forms
	// holds the text of each form. Both are set only for plural messages.
	countParam string
	forms      map[plural.Form]string
}

type catalog map[string]entry

// Bundle holds the catalogs of every supported language. It is immutable
// after creation and safe for concurrent use.
type Bundle struct {
	supported []language.Tag // supported[0] is the fallback
	catalogs  map[language.Tag]catalog
	matcher   language.Matcher
}

// NewBundle loads and validates every embedded catalog.
func NewBundle() (*Bundle, error) {
	files, err := fs.Glob(localeFiles, "locales/*.json")
	if err != nil {
		return nil, fmt.Errorf("i18n: list catalogs: %w", err)
	}

	b := &Bundle{catalogs: map[language.Tag]catalog{}}
	for _, file := range files {
		tag, err := language.Parse(strings.TrimSuffix(path.Base(file), ".json"))
		if err != nil {
			return nil, fmt.Errorf("i18n: catalog file %s is not named after a BCP 47 tag: %w", file, err)
		}
		raw, err := localeFiles.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("i18n: read %s: %w", file, err)
		}
		cat, err := parseCatalog(raw)
		if err != nil {
			return nil, fmt.Errorf("i18n: parse %s: %w", file, err)
		}
		b.catalogs[tag] = cat
	}

	if _, ok := b.catalogs[FallbackLanguage]; !ok {
		return nil, fmt.Errorf("i18n: missing catalog for fallback language %s", FallbackLanguage)
	}
	if err := b.validate(); err != nil {
		return nil, err
	}

	// The fallback must be first: the matcher returns index 0 when nothing
	// matches.
	b.supported = []language.Tag{FallbackLanguage}
	for tag := range b.catalogs {
		if tag != FallbackLanguage {
			b.supported = append(b.supported, tag)
		}
	}
	slices.SortFunc(b.supported[1:], func(a, c language.Tag) int { return strings.Compare(a.String(), c.String()) })
	b.matcher = language.NewMatcher(b.supported)
	return b, nil
}

// Supported returns the supported languages, fallback first.
func (b *Bundle) Supported() []language.Tag {
	return slices.Clone(b.supported)
}

// Match returns a Localizer for the best supported language in an HTTP
// Accept-Language header value. An empty, invalid, oversized or unsupported
// header yields the fallback language.
func (b *Bundle) Match(acceptLanguage string) *Localizer {
	idx := 0
	if acceptLanguage != "" && len(acceptLanguage) <= maxAcceptLanguageLength {
		if tags, _, err := language.ParseAcceptLanguage(acceptLanguage); err == nil && len(tags) > 0 {
			_, matched, confidence := b.matcher.Match(tags...)
			if confidence != language.No {
				idx = matched
			}
		}
	}
	return b.localizer(b.supported[idx])
}

// For returns a Localizer for the best supported match of tag, for example a
// customer's stored language preference.
func (b *Bundle) For(tag language.Tag) *Localizer {
	_, idx, confidence := b.matcher.Match(tag)
	if confidence == language.No {
		idx = 0
	}
	return b.localizer(b.supported[idx])
}

func (b *Bundle) localizer(tag language.Tag) *Localizer {
	return &Localizer{
		tag:     tag,
		catalog: b.catalogs[tag],
		printer: message.NewPrinter(tag),
	}
}

// validate checks every catalog against the fallback catalog.
func (b *Bundle) validate() error {
	reference := b.catalogs[FallbackLanguage]
	var problems []error

	for tag, cat := range b.catalogs {
		for key := range reference {
			if _, ok := cat[key]; !ok {
				problems = append(problems, fmt.Errorf("%s: missing key %q", tag, key))
			}
		}
		for key, e := range cat {
			ref, ok := reference[key]
			if !ok {
				problems = append(problems, fmt.Errorf("%s: key %q does not exist in the %s catalog", tag, key, FallbackLanguage))
				continue
			}
			allowed := ref.placeholders()
			for name := range e.placeholders() {
				if !allowed[name] {
					problems = append(problems, fmt.Errorf("%s: key %q uses placeholder {%s} unknown to the %s message", tag, key, name, FallbackLanguage))
				}
			}
			if e.countParam != ref.countParam {
				problems = append(problems, fmt.Errorf("%s: key %q must use count parameter %q like the %s message", tag, key, ref.countParam, FallbackLanguage))
			}
		}
	}

	if len(problems) > 0 {
		slices.SortFunc(problems, func(a, c error) int { return strings.Compare(a.Error(), c.Error()) })
		return fmt.Errorf("i18n: invalid catalogs: %w", errors.Join(problems...))
	}
	return nil
}

func parseCatalog(raw []byte) (catalog, error) {
	var items map[string]json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}

	cat := make(catalog, len(items))
	for key, value := range items {
		var text string
		if err := json.Unmarshal(value, &text); err == nil {
			if text == "" {
				return nil, fmt.Errorf("key %q: empty message", key)
			}
			cat[key] = entry{text: text}
			continue
		}

		var fields map[string]string
		if err := json.Unmarshal(value, &fields); err != nil {
			return nil, fmt.Errorf("key %q: must be a string or an object of plural forms", key)
		}
		e := entry{countParam: fields["count"], forms: map[plural.Form]string{}}
		if e.countParam == "" {
			return nil, fmt.Errorf("key %q: plural message needs a \"count\" parameter name", key)
		}
		for name, text := range fields {
			if name == "count" {
				continue
			}
			form, ok := pluralForms[name]
			if !ok {
				return nil, fmt.Errorf("key %q: unknown plural form %q", key, name)
			}
			e.forms[form] = text
		}
		if e.forms[plural.Other] == "" {
			return nil, fmt.Errorf("key %q: plural message needs an \"other\" form", key)
		}
		cat[key] = e
	}
	return cat, nil
}

// placeholders returns the placeholder names used by any form of e.
func (e entry) placeholders() map[string]bool {
	names := map[string]bool{}
	texts := []string{e.text}
	for _, t := range e.forms {
		texts = append(texts, t)
	}
	for _, t := range texts {
		for _, m := range placeholderPattern.FindAllStringSubmatch(t, -1) {
			names[m[1]] = true
		}
	}
	return names
}
