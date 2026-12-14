// Package responses defines the JSON response envelopes of the HTTP API and
// helpers to write them. Every error response has the same shape:
//
//	{"error": {"code": "...", "message": "...", "request_id": "...", "details": [...]}}
//
// Codes are stable and machine-readable; messages are safe to show to users
// and never contain internal details (SQL, stack traces, hostnames).
package responses

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"learninggo/internal/shared/logger"
)

// Stable API error codes.
const (
	CodeValidationFailed       = "VALIDATION_FAILED"
	CodeMalformedJSON          = "MALFORMED_JSON"
	CodeUnsupportedMediaType   = "UNSUPPORTED_MEDIA_TYPE"
	CodePayloadTooLarge        = "PAYLOAD_TOO_LARGE"
	CodeEmailAlreadyRegistered = "EMAIL_ALREADY_REGISTERED"
	CodeRateLimited            = "RATE_LIMITED"
	CodeNotFound               = "NOT_FOUND"
	CodeMethodNotAllowed       = "METHOD_NOT_ALLOWED"
	CodeServiceUnavailable     = "SERVICE_UNAVAILABLE"
	CodeInternal               = "INTERNAL_ERROR"
)

// DataEnvelope wraps successful payloads: {"data": ...}.
type DataEnvelope struct {
	Data any `json:"data"`
}

// ErrorEnvelope wraps error payloads: {"error": ...}.
type ErrorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody describes an error.
type ErrorBody struct {
	Code      string        `json:"code"`
	Message   string        `json:"message"`
	RequestID string        `json:"request_id,omitempty"`
	Details   []FieldDetail `json:"details,omitempty"`
}

// FieldDetail describes a validation problem on one request field.
type FieldDetail struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type requestIDKey struct{}

// WithRequestID stores the request's correlation ID in ctx so every error
// response can include it. Set by the request ID middleware.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID returns the correlation ID stored in ctx, or "".
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// JSON writes payload as JSON with the given status. A failure to encode or
// write (typically the client disconnecting) can no longer be reported to
// the client, so it is logged.
func JSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		logger.FromContext(r.Context()).WarnContext(r.Context(), "write response body failed", slog.Any("error", err))
	}
}

// Data writes a successful {"data": payload} response.
func Data(w http.ResponseWriter, r *http.Request, status int, payload any) {
	JSON(w, r, status, DataEnvelope{Data: payload})
}

// Error writes an error response carrying the request's correlation ID.
func Error(w http.ResponseWriter, r *http.Request, status int, code, message string, details ...FieldDetail) {
	JSON(w, r, status, ErrorEnvelope{Error: ErrorBody{
		Code:      code,
		Message:   message,
		RequestID: RequestID(r.Context()),
		Details:   details,
	}})
}

// InternalError writes a generic 500. The underlying cause must be logged by
// the caller; it is never sent to the client.
func InternalError(w http.ResponseWriter, r *http.Request) {
	Error(w, r, http.StatusInternalServerError, CodeInternal, "an unexpected error occurred")
}
