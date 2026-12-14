// Package enums defines closed sets of domain values.
package enums

// CustomerStatus is the lifecycle state of a customer account.
//
// The database constrains the column to these values; adding a status
// requires a migration that widens that constraint first.
type CustomerStatus string

const (
	// CustomerStatusActive is an account that can be used normally. New
	// accounts start active because email verification is not part of the
	// current registration flow.
	CustomerStatusActive CustomerStatus = "active"
)
