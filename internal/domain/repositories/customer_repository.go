// Package repositories declares the persistence contracts the domain needs.
// Implementations live in the infrastructure layer.
package repositories

import (
	"context"

	"learninggo/internal/domain/entities"
)

// CustomerRepository persists customer accounts.
type CustomerRepository interface {
	// Create stores a new customer.
	//
	// It must return domainerrors.ErrEmailAlreadyRegistered when another
	// customer already uses the same normalized email. Uniqueness must be
	// enforced atomically by the storage (for example a unique constraint),
	// not by a read-then-write check, so concurrent registrations of the
	// same email cannot both succeed.
	Create(ctx context.Context, customer *entities.Customer) error
}
