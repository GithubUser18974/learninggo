// Package dto contains the input and output shapes of application use cases.
// They are independent of both the HTTP request/response formats and the
// domain entities, so each layer can evolve without breaking the others.
package dto

import "time"

// RegisterCustomerInput is the raw, unvalidated registration data.
type RegisterCustomerInput struct {
	Email    string
	Password string
	FullName string
	// CountryCode is an ISO 3166-1 alpha-2 code.
	CountryCode string
	// Language is a BCP 47 language tag.
	Language string
}

// RegisterCustomerOutput describes the newly created account. It never
// contains the password or its hash.
type RegisterCustomerOutput struct {
	ID          string
	Email       string
	FullName    string
	CountryCode string
	Language    string
	Status      string
	CreatedAt   time.Time
}
