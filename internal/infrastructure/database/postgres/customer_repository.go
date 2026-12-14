package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"learninggo/internal/domain/entities"
	domainerrors "learninggo/internal/domain/errors"
)

const (
	// pgUniqueViolation is the SQLSTATE for unique_violation.
	pgUniqueViolation = "23505"
	// customersEmailUniqueConstraint must match the constraint name in
	// migrations/000001_create_customers.up.sql.
	customersEmailUniqueConstraint = "customers_email_key"
)

// CustomerRepository is the PostgreSQL implementation of
// repositories.CustomerRepository.
type CustomerRepository struct {
	pool         *pgxpool.Pool
	queryTimeout time.Duration
}

// NewCustomerRepository returns a repository whose queries are each bounded
// by queryTimeout, in addition to any deadline already on the caller's
// context.
func NewCustomerRepository(pool *pgxpool.Pool, queryTimeout time.Duration) *CustomerRepository {
	return &CustomerRepository{pool: pool, queryTimeout: queryTimeout}
}

const insertCustomerSQL = `
INSERT INTO customers (id, email, password_hash, full_name, country_code, language_tag, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`

// Create inserts a customer. Email uniqueness is enforced by the
// customers_email_key unique constraint, which makes concurrent
// registrations of the same email safe: exactly one insert succeeds.
func (r *CustomerRepository) Create(ctx context.Context, c *entities.Customer) error {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	_, err := r.pool.Exec(ctx, insertCustomerSQL,
		c.ID,
		c.Email.String(),
		c.PasswordHash,
		c.FullName.String(),
		c.Country.String(),
		c.Language.String(),
		string(c.Status),
		c.CreatedAt,
		c.UpdatedAt,
	)
	if err == nil {
		return nil
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == customersEmailUniqueConstraint {
		return domainerrors.ErrEmailAlreadyRegistered
	}
	return fmt.Errorf("insert customer: %w", err)
}
