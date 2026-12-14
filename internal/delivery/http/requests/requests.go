// Package requests defines HTTP request bodies and strict JSON decoding.
package requests

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
)

// Decoding errors, mapped to HTTP responses by the handlers.
var (
	ErrUnsupportedMediaType = errors.New("content type must be application/json")
	ErrBodyTooLarge         = errors.New("request body too large")
	ErrMalformedJSON        = errors.New("malformed JSON body")
)

// RegisterCustomerRequest is the body of POST /api/v1/auth/register.
//
// Only these fields are accepted; any other field (for example "status" or
// "id") makes the request fail, which prevents mass-assignment attacks.
type RegisterCustomerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	FullName    string `json:"full_name"`
	CountryCode string `json:"country_code"`
	Language    string `json:"language"`
}

// DecodeJSON strictly decodes a single JSON object from the request body
// into dst:
//   - Content-Type must be application/json,
//   - the body is capped at maxBytes (protects memory against oversized
//     payloads),
//   - unknown fields are rejected,
//   - trailing data after the object is rejected.
//
// w is required so http.MaxBytesReader can tell the server to close the
// connection when the limit is exceeded.
func DecodeJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return ErrUnsupportedMediaType
	}

	body := http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return classifyDecodeError(err)
	}
	// A second Decode must hit EOF; anything else means extra content.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err != nil {
			if decodeErr := classifyDecodeError(err); errors.Is(decodeErr, ErrBodyTooLarge) {
				return decodeErr
			}
		}
		return fmt.Errorf("%w: body must contain a single JSON object", ErrMalformedJSON)
	}
	return nil
}

func classifyDecodeError(err error) error {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return ErrBodyTooLarge
	}
	// The JSON decoder's messages describe the client's own input (field
	// names, offsets) and contain no server internals, so they are useful
	// and safe to return.
	return fmt.Errorf("%w: %s", ErrMalformedJSON, err.Error())
}
