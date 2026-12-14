// Package routes assembles the HTTP router and the middleware stack.
package routes

import (
	"log/slog"
	"net/http"

	"learninggo/internal/delivery/http/handlers"
	"learninggo/internal/delivery/http/middleware"
	"learninggo/internal/delivery/http/responses"
	"learninggo/internal/shared/i18n"
)

// Dependencies are the handlers and policies the router needs.
type Dependencies struct {
	Logger            *slog.Logger
	I18n              *i18n.Bundle
	Auth              *handlers.AuthHandler
	Health            *handlers.HealthHandler
	RegisterRateLimit *middleware.IPRateLimiter
}

// New returns the application's root handler.
//
// Middleware order (outermost first): request ID (so every later log line
// and error carries it), locale (so every later error, including 429 and
// recovered panics, is in the caller's language), access log (so it sees
// the final status, including recovered panics), panic recovery, security
// headers.
func New(d Dependencies) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health/live", d.Health.Live)
	mux.HandleFunc("GET /health/ready", d.Health.Ready)

	mux.Handle("POST /api/v1/auth/register", d.RegisterRateLimit.Middleware(http.HandlerFunc(d.Auth.Register)))
	mux.Handle("/api/v1/auth/register", methodNotAllowed(http.MethodPost))

	// Catch-all so unknown paths get the standard JSON error shape instead
	// of the default plain-text 404.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		responses.Error(w, r, http.StatusNotFound, responses.CodeNotFound)
	})

	return middleware.Chain(mux,
		middleware.RequestID(d.Logger),
		middleware.Locale(d.I18n),
		middleware.AccessLog,
		middleware.Recover,
		middleware.SecurityHeaders,
	)
}

// methodNotAllowed answers 405 in the standard JSON error shape. The mux
// prefers the more specific "METHOD /path" pattern, so this only runs for
// methods that path does not support.
func methodNotAllowed(allowed string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allowed)
		responses.Error(w, r, http.StatusMethodNotAllowed, responses.CodeMethodNotAllowed)
	})
}
