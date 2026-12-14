package middleware

import (
	"net/http"

	"learninggo/internal/shared/i18n"
)

// Locale negotiates the response language from the Accept-Language header
// and stores the matching i18n.Localizer in the request context, so every
// later layer (handlers, rate limiter, panic recovery) answers in the same
// language.
//
// It sets two response headers:
//   - Content-Language: the language actually used, so clients know whether
//     their preference was honoured or the fallback (English) was used.
//   - Vary: Accept-Language: responses differ by that header, so shared
//     caches must not serve an Arabic error to an English-speaking client.
//
// Unauthenticated endpoints such as registration can only use the header.
// Once customers can log in, their stored language preference should take
// precedence over it (see i18n.Bundle.For).
func Locale(bundle *i18n.Bundle) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			loc := bundle.Match(r.Header.Get("Accept-Language"))

			w.Header().Set("Content-Language", loc.Language().String())
			w.Header().Add("Vary", "Accept-Language")

			next.ServeHTTP(w, r.WithContext(i18n.WithLocalizer(r.Context(), loc)))
		})
	}
}
