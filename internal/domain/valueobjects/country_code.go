package valueobjects

import (
	"strings"

	"golang.org/x/text/language"

	domainerrors "learninggo/internal/domain/errors"
)

// CountryCode is an ISO 3166-1 alpha-2 country code in upper case (e.g. "EG",
// "DE", "US"). It identifies the customer's country of residence, which later
// drives market-specific rules such as tax, currency and shipping.
type CountryCode struct {
	value string
}

// NewCountryCode validates a country code.
//
// Only alpha-2 codes for actual countries and territories are accepted:
// numeric codes ("818"), alpha-3 codes ("EGY"), macro-regions ("EU", "419")
// and the unknown region ("ZZ") are rejected. Validation uses the CLDR region
// registry bundled with golang.org/x/text, so no country list is hardcoded.
//
// Note that this checks that the country exists, not that the platform
// operates in it. Restricting registration to active markets is a business
// decision that belongs to market configuration.
func NewCountryCode(raw string) (CountryCode, error) {
	const field = "country_code"

	normalized := strings.ToUpper(strings.TrimSpace(raw))
	if normalized == "" {
		return CountryCode{}, &domainerrors.Violation{Field: field, Code: domainerrors.CodeRequired, Message: "country code is required"}
	}
	if len(normalized) != 2 || normalized[0] < 'A' || normalized[0] > 'Z' || normalized[1] < 'A' || normalized[1] > 'Z' {
		return CountryCode{}, invalidCountry()
	}

	region, err := language.ParseRegion(normalized)
	if err != nil || !region.IsCountry() || region.String() != normalized {
		return CountryCode{}, invalidCountry()
	}

	return CountryCode{value: normalized}, nil
}

// String returns the upper-case alpha-2 code.
func (c CountryCode) String() string {
	return c.value
}

func invalidCountry() *domainerrors.Violation {
	return &domainerrors.Violation{Field: "country_code", Code: domainerrors.CodeInvalidValue, Message: "country code must be an ISO 3166-1 alpha-2 code such as EG or DE"}
}
