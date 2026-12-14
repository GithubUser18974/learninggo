// Package usecases implements the application's business workflows. Each use
// case orchestrates domain objects and infrastructure contracts to fulfil one
// business operation, independently of how it is triggered (HTTP, queue...).
package usecases

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"learninggo/internal/application/dto"
	"learninggo/internal/application/interfaces"
	"learninggo/internal/domain/entities"
	domainerrors "learninggo/internal/domain/errors"
	"learninggo/internal/domain/repositories"
	"learninggo/internal/domain/valueobjects"
	"learninggo/internal/shared/logger"
)

// RegisterCustomer creates a new customer account.
type RegisterCustomer struct {
	customers repositories.CustomerRepository
	hasher    interfaces.PasswordHasher
	ids       interfaces.IDGenerator
	clock     interfaces.Clock
}

// NewRegisterCustomer wires the use case with its dependencies.
func NewRegisterCustomer(
	customers repositories.CustomerRepository,
	hasher interfaces.PasswordHasher,
	ids interfaces.IDGenerator,
	clock interfaces.Clock,
) *RegisterCustomer {
	return &RegisterCustomer{customers: customers, hasher: hasher, ids: ids, clock: clock}
}

// Execute registers a customer.
//
// Workflow:
//  1. Validate and normalize every field, collecting all violations so the
//     client can correct everything at once (*domainerrors.ValidationError).
//  2. Hash the password with the configured slow hash.
//  3. Persist the account. Email uniqueness is enforced atomically by the
//     repository; a duplicate returns domainerrors.ErrEmailAlreadyRegistered.
//  4. Write an audit log entry.
//
// The email is deliberately not checked for existence before hashing: a
// separate lookup would race with concurrent registrations and would make
// "email exists" responses measurably faster than successful ones, which
// helps attackers enumerate accounts by timing.
func (uc *RegisterCustomer) Execute(ctx context.Context, in dto.RegisterCustomerInput) (dto.RegisterCustomerOutput, error) {
	fields, err := validateRegistration(in)
	if err != nil {
		return dto.RegisterCustomerOutput{}, err
	}

	hash, err := uc.hasher.Hash(ctx, fields.password.Reveal())
	if err != nil {
		return dto.RegisterCustomerOutput{}, fmt.Errorf("hash password: %w", err)
	}

	id, err := uc.ids.NewID()
	if err != nil {
		return dto.RegisterCustomerOutput{}, fmt.Errorf("generate customer id: %w", err)
	}

	customer, err := entities.NewCustomer(entities.NewCustomerParams{
		ID:           id,
		Email:        fields.email,
		PasswordHash: hash,
		FullName:     fields.fullName,
		Country:      fields.country,
		Language:     fields.language,
		Now:          uc.clock.Now(),
	})
	if err != nil {
		return dto.RegisterCustomerOutput{}, fmt.Errorf("build customer: %w", err)
	}

	if err := uc.customers.Create(ctx, customer); err != nil {
		if errors.Is(err, domainerrors.ErrEmailAlreadyRegistered) {
			return dto.RegisterCustomerOutput{}, err
		}
		return dto.RegisterCustomerOutput{}, fmt.Errorf("store customer: %w", err)
	}

	// Audit trail. Only the opaque ID and non-identifying market data are
	// logged; the email and name are personal data and stay out of logs.
	logger.FromContext(ctx).InfoContext(ctx, "customer registered",
		slog.String("event", "customer.registered"),
		slog.String("customer_id", customer.ID),
		slog.String("country_code", customer.Country.String()),
	)

	return dto.RegisterCustomerOutput{
		ID:          customer.ID,
		Email:       customer.Email.String(),
		FullName:    customer.FullName.String(),
		CountryCode: customer.Country.String(),
		Language:    customer.Language.String(),
		Status:      string(customer.Status),
		CreatedAt:   customer.CreatedAt,
	}, nil
}

// registrationFields holds the validated value objects of a registration.
type registrationFields struct {
	email    valueobjects.Email
	password valueobjects.Password
	fullName valueobjects.FullName
	country  valueobjects.CountryCode
	language valueobjects.LanguageTag
}

// validateRegistration builds every value object and aggregates all
// violations into one *domainerrors.ValidationError.
func validateRegistration(in dto.RegisterCustomerInput) (registrationFields, error) {
	var (
		fields     registrationFields
		violations []*domainerrors.Violation
		err        error
	)

	collect := func(err error) {
		var v *domainerrors.Violation
		if errors.As(err, &v) {
			violations = append(violations, v)
		}
	}

	if fields.email, err = valueobjects.NewEmail(in.Email); err != nil {
		collect(err)
	}
	// The password check compares against the email; when the email itself
	// is invalid fields.email is empty and that comparison is skipped.
	if fields.password, err = valueobjects.NewPassword(in.Password, fields.email); err != nil {
		collect(err)
	}
	if fields.fullName, err = valueobjects.NewFullName(in.FullName); err != nil {
		collect(err)
	}
	if fields.country, err = valueobjects.NewCountryCode(in.CountryCode); err != nil {
		collect(err)
	}
	if fields.language, err = valueobjects.NewLanguageTag(in.Language); err != nil {
		collect(err)
	}

	if len(violations) > 0 {
		return registrationFields{}, &domainerrors.ValidationError{Violations: violations}
	}
	return fields, nil
}
