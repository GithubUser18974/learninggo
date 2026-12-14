// Package entities contains the domain's business entities: objects with an
// identity and a lifecycle, whose invariants are enforced by constructors.
package entities

import (
	"errors"
	"time"

	"learninggo/internal/domain/enums"
	"learninggo/internal/domain/valueobjects"
)

// Customer is a person who holds an account on the platform.
//
// A Customer never holds a plaintext password, only the encoded hash. The
// hash format is owned by the password hasher implementation and is opaque
// to the domain.
type Customer struct {
	ID           string
	Email        valueobjects.Email
	PasswordHash string
	FullName     valueobjects.FullName
	Country      valueobjects.CountryCode
	Language     valueobjects.LanguageTag
	Status       enums.CustomerStatus
	// CreatedAt and UpdatedAt are always stored in UTC.
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewCustomerParams holds the already-validated values needed to register a
// customer.
type NewCustomerParams struct {
	ID           string
	Email        valueobjects.Email
	PasswordHash string
	FullName     valueobjects.FullName
	Country      valueobjects.CountryCode
	Language     valueobjects.LanguageTag
	Now          time.Time
}

// NewCustomer creates a newly registered, active customer.
//
// The value objects guarantee their own validity; this constructor only
// checks the values that are produced by infrastructure (ID, hash, clock),
// which indicate a programming error, not bad customer input, when missing.
func NewCustomer(p NewCustomerParams) (*Customer, error) {
	if p.ID == "" {
		return nil, errors.New("customer id is required")
	}
	if p.PasswordHash == "" {
		return nil, errors.New("customer password hash is required")
	}
	if p.Now.IsZero() {
		return nil, errors.New("customer creation time is required")
	}

	now := p.Now.UTC()
	return &Customer{
		ID:           p.ID,
		Email:        p.Email,
		PasswordHash: p.PasswordHash,
		FullName:     p.FullName,
		Country:      p.Country,
		Language:     p.Language,
		Status:       enums.CustomerStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}
