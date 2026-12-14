package responses

import "time"

// CustomerResponse is the public representation of a customer account.
// It is separate from the domain entity so internal fields (password hash)
// can never be serialized by accident.
type CustomerResponse struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	FullName    string    `json:"full_name"`
	CountryCode string    `json:"country_code"`
	Language    string    `json:"language"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}
