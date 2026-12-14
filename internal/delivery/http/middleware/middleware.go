// Package middleware contains cross-cutting HTTP concerns: correlation IDs,
// access logging, panic recovery, security headers and rate limiting.
package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"learninggo/internal/delivery/http/responses"
	"learninggo/internal/shared/logger"
)

// RequestIDHeader carries the correlation ID in requests and responses.
const RequestIDHeader = "X-Request-ID"

// maxIncomingRequestIDLength bounds client-supplied IDs to keep logs sane.
const maxIncomingRequestIDLength = 64

// Middleware wraps an http.Handler.
type Middleware func(http.Handler) http.Handler

// Chain applies middlewares so that the first one is the outermost.
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// RequestID assigns every request a correlation ID, echoes it in the
// response header, and stores both the ID and an enriched logger in the
// request context.
//
// An incoming X-Request-ID (set by an upstream gateway) is reused only if it
// is short and made of safe characters; otherwise a new one is generated, so
// clients cannot inject arbitrary content into logs.
func RequestID(base *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := r.Header.Get(RequestIDHeader)
			if !isSafeRequestID(id) {
				id = newRequestID()
			}
			w.Header().Set(RequestIDHeader, id)

			ctx := responses.WithRequestID(r.Context(), id)
			ctx = logger.WithContext(ctx, base.With(slog.String("request_id", id)))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func isSafeRequestID(id string) bool {
	if id == "" || len(id) > maxIncomingRequestIDLength {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

// newRequestID returns 128 random bits as hex. crypto/rand.Read never
// returns an error on supported platforms (it panics instead), per its
// documentation since Go 1.24, so there is no error to handle here.
func newRequestID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// statusRecorder captures the status code and body size for access logs.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}

// AccessLog logs one structured line per request. Only method, path, status,
// size and latency are logged: never headers, query strings or bodies, which
// may contain credentials or personal data.
func AccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)

		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		logger.FromContext(r.Context()).InfoContext(r.Context(), "http request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", status),
			slog.Int("bytes", rec.bytes),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
	})
}

// Recover turns a panic into a generic 500 response and logs the stack trace
// server-side only. http.ErrAbortHandler is re-raised because it is the
// standard way to abort a response deliberately.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
			logger.FromContext(r.Context()).ErrorContext(r.Context(), "panic while handling request",
				slog.Any("panic", rec),
				slog.String("stack", string(debug.Stack())),
			)
			responses.InternalError(w, r)
		}()
		next.ServeHTTP(w, r)
	})
}

// SecurityHeaders sets defensive headers suitable for a JSON API:
//   - nosniff: browsers must not reinterpret JSON as HTML/script,
//   - a CSP and frame-ancestors that forbid rendering or framing responses,
//   - no-store: responses may contain personal data and must not be cached,
//   - HSTS: browsers stick to HTTPS once they have seen it over TLS (ignored
//     on plain HTTP, so harmless in local development).
//
// No CORS headers are set: cross-origin browser calls are denied by default
// until trusted frontend origins are defined.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		next.ServeHTTP(w, r)
	})
}
