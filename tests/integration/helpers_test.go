//go:build integration

package integration

import "learninggo/internal/application/dto"

// dtoInput returns a valid registration for the given email.
func dtoInput(email string) dto.RegisterCustomerInput {
	return dto.RegisterCustomerInput{
		Email:       email,
		Password:    "correct horse battery",
		FullName:    "Race Tester",
		CountryCode: "US",
		Language:    "en-US",
	}
}
