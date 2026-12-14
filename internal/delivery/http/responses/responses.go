// Package responses defines the JSON response envelopes of the HTTP API and
// helpers to write them. Every error response has the same shape:
//
//	{"error": {"code": "...", "message": "...", "request_id": "...", "details": [...]}}
//
// Codes are stable and machine-readable; messages are safe to show to users
// and never contain internal details (SQL, stack traces, hostnames).
//
// Messages are localized: they are looked up in the i18n catalogs using the
// language the locale middleware negotiated for the request. Clients that
// prefer to translate on their side can ignore "message" and use "code",
// "field" and "params", which never change with the language.
package responses

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"learninggo/internal/shared/i18n"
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
	Field string `json:"field"`
	Code  string `json:"code"`
	// Params are the values the message is built from, such as {"min": 12}.
	Params map[string]int `json:"params,omitempty"`
	// Message is filled in by Error from the catalogs; callers leave it empty.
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

// Error writes an error response in the request's language, carrying the
// request's correlation ID.
//
// The top-level message comes from the catalog key "error.<code>". Each
// detail's message comes from "violation.<field>.<code>", falling back to
// the generic "violation.<code>" when no field-specific text exists.
func Error(w http.ResponseWriter, r *http.Request, status int, code string, details ...FieldDetail) {
	loc := i18n.FromContext(r.Context())
	for i := range details {
		d := &details[i]
		d.Message = loc.Translate(d.Params, "violation."+d.Field+"."+d.Code, "violation."+d.Code)
	}
	JSON(w, r, status, ErrorEnvelope{Error: ErrorBody{
		Code:      code,
		Message:   loc.Translate(nil, "error."+code),
		RequestID: RequestID(r.Context()),
		Details:   details,
	}})
}

// InternalError writes a generic 500. The underlying cause must be logged by
// the caller; it is never sent to the client.
func InternalError(w http.ResponseWriter, r *http.Request) {
	Error(w, r, http.StatusInternalServerError, CodeInternal)
}
