package i18n

import (
	"context"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// Localizer translates messages into one language. It is immutable and safe
// for concurrent use.
//
// A nil *Localizer is valid: Translate then returns the first key unchanged.
// This keeps code paths that run without the locale middleware (for example
// a unit test of a single handler) from crashing, while making the missing
// setup obvious.
type Localizer struct {
	tag     language.Tag
	catalog catalog
	printer *message.Printer
}

// Language returns the language messages are produced in.
func (l *Localizer) Language() language.Tag {
	if l == nil {
		return FallbackLanguage
	}
	return l.tag
}

// Translate returns the message for the first key that exists in the
// catalog, with {placeholders} replaced by params. Listing several keys lets
// callers go from specific to generic, for example
// "violation.password.TOO_SHORT" then "violation.TOO_SHORT".
//
// If no key exists, the first key is returned. Catalog validation at startup
// guarantees every language has the same keys, so this only happens for a
// key that no catalog defines, which is a programming error.
func (l *Localizer) Translate(params map[string]int, keys ...string) string {
	if len(keys) == 0 {
		return ""
	}
	if l == nil {
		return keys[0]
	}
	for _, key := range keys {
		if e, ok := l.catalog[key]; ok {
			return l.render(e, params)
		}
	}
	return keys[0]
}

func (l *Localizer) render(e entry, params map[string]int) string {
	text := e.text
	if e.forms != nil {
		text = e.forms[plural.Other]
		if n, ok := params[e.countParam]; ok {
			// CLDR plural rules for integers: i = n, no fraction digits.
			form := plural.Cardinal.MatchPlural(l.tag, n, 0, 0, 0, 0)
			if t, ok := e.forms[form]; ok {
				text = t
			}
		}
	}
	return placeholderPattern.ReplaceAllStringFunc(text, func(match string) string {
		name := match[1 : len(match)-1]
		if v, ok := params[name]; ok {
			return l.printer.Sprintf("%d", v)
		}
		return match
	})
}

type contextKey struct{}

// WithLocalizer returns a copy of ctx carrying l.
func WithLocalizer(ctx context.Context, l *Localizer) context.Context {
	return context.WithValue(ctx, contextKey{}, l)
}

// FromContext returns the Localizer stored in ctx, or nil (see Localizer).
func FromContext(ctx context.Context) *Localizer {
	l, _ := ctx.Value(contextKey{}).(*Localizer)
	return l
}
