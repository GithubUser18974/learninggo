// Package handlers adapts HTTP requests to application use cases. Handlers
// only parse input, call a use case and map the result to a response; they
// contain no business rules.
package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"learninggo/internal/application/dto"
	"learninggo/internal/delivery/http/requests"
	"learninggo/internal/delivery/http/responses"
	domainerrors "learninggo/internal/domain/errors"
	"learninggo/internal/shared/logger"
)

// maxRegisterBodyBytes caps the registration body. The largest legitimate
// body (254-byte email, 128-character password and 100-character name, each
// up to 4 bytes per character, plus JSON syntax) is well under 2 KiB.
const maxRegisterBodyBytes = 8 << 10

// CustomerRegistrar is the use case the handler depends on.
type CustomerRegistrar interface {
	Execute(ctx context.Context, in dto.RegisterCustomerInput) (dto.RegisterCustomerOutput, error)
}

// AuthHandler serves the authentication endpoints.
type AuthHandler struct {
	register CustomerRegistrar
}

// NewAuthHandler returns an AuthHandler.
func NewAuthHandler(register CustomerRegistrar) *AuthHandler {
	return &AuthHandler{register: register}
}

// Register handles POST /api/v1/auth/register.
//
// Responses: 201 created, 400 malformed JSON, 409 email already registered,
// 413 body too large, 415 wrong content type, 422 validation failed,
// 429 rate limited (middleware), 503 overloaded, 500 unexpected error.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req requests.RegisterCustomerRequest
	if err := requests.DecodeJSON(w, r, maxRegisterBodyBytes, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}

	out, err := h.register.Execute(r.Context(), dto.RegisterCustomerInput{
		Email:       req.Email,
		Password:    req.Password,
		FullName:    req.FullName,
		CountryCode: req.CountryCode,
		Language:    req.Language,
	})
	if err != nil {
		writeRegisterError(w, r, err)
		return
	}

	responses.Data(w, r, http.StatusCreated, responses.CustomerResponse{
		ID:          out.ID,
		Email:       out.Email,
		FullName:    out.FullName,
		CountryCode: out.CountryCode,
		Language:    out.Language,
		Status:      out.Status,
		CreatedAt:   out.CreatedAt,
	})
}

func writeDecodeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, requests.ErrUnsupportedMediaType):
		responses.Error(w, r, http.StatusUnsupportedMediaType, responses.CodeUnsupportedMediaType, "content type must be application/json")
	case errors.Is(err, requests.ErrBodyTooLarge):
		responses.Error(w, r, http.StatusRequestEntityTooLarge, responses.CodePayloadTooLarge, "request body is too large")
	default:
		responses.Error(w, r, http.StatusBadRequest, responses.CodeMalformedJSON, err.Error())
	}
}

// writeRegisterError maps use-case errors to HTTP responses.
//
// SECURITY: answering 409 for a taken email tells the caller that an account
// exists for that address (account enumeration). That is accepted for now
// because the alternative (always 202 and notify by email) requires email
// delivery, which is out of scope; per-IP rate limiting reduces the risk.
func writeRegisterError(w http.ResponseWriter, r *http.Request, err error) {
	var validationErr *domainerrors.ValidationError
	switch {
	case errors.As(err, &validationErr):
		details := make([]responses.FieldDetail, 0, len(validationErr.Violations))
		for _, v := range validationErr.Violations {
			details = append(details, responses.FieldDetail{Field: v.Field, Code: v.Code, Message: v.Message})
		}
		responses.Error(w, r, http.StatusUnprocessableEntity, responses.CodeValidationFailed, "the request contains invalid fields", details...)

	case errors.Is(err, domainerrors.ErrEmailAlreadyRegistered):
		responses.Error(w, r, http.StatusConflict, responses.CodeEmailAlreadyRegistered, "an account with this email already exists")

	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		// Either the server is overloaded (waiting for hashing capacity or a
		// database connection took too long) or the client went away.
		logger.FromContext(r.Context()).WarnContext(r.Context(), "register customer timed out", slog.Any("error", err))
		responses.Error(w, r, http.StatusServiceUnavailable, responses.CodeServiceUnavailable, "the service is busy, please retry later")

	default:
		logger.FromContext(r.Context()).ErrorContext(r.Context(), "register customer failed", slog.Any("error", err))
		responses.InternalError(w, r)
	}
}
