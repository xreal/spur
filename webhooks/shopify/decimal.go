package shopify

import (
	"strings"

	"app/pkg/events"
)

// decimal is an amount in major units. Shopify writes most as strings and
// some as numbers; an absent or null one is empty and counts as 0.
type decimal string

func (d *decimal) UnmarshalJSON(value []byte) error {
	*d = decimal(strings.Trim(string(value), `"`))
	if *d == "null" {
		*d = ""
	}

	return nil
}

func (d decimal) cents(currency string) int64 {
	cents, _ := events.ParseMajorUnits(string(d), currency)

	return cents
}
