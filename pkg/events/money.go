package events

import (
	"math"
	"strconv"
	"strings"
)

// ISO 4217 minor units that differ from the usual two. CLDR (and so Intl)
// shows 0 digits for HUF or IDR where ISO keeps 2, which would put a 100x
// error into revenue; this table follows ISO.
var minorUnitExceptions = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0, "PYG": 0,
	"RWF": 0, "UGX": 0, "UYI": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
	"CLF": 4, "UYW": 4,
}

// MinorUnits is the number of decimal digits of the currency's minor unit.
func MinorUnits(currency string) int {
	if digits, ok := minorUnitExceptions[strings.ToUpper(currency)]; ok {
		return digits
	}

	return 2
}

// ParseMinorUnits reads an amount the way merchants write it: an integer is
// already in minor units ("4990" is 49.90 EUR), a decimal is in major units
// ("49.90" is 4990 cents, "1200.0" JPY is 1200 yen).
func ParseMinorUnits(amount, currency string) (int64, bool) {
	amount = strings.TrimSpace(amount)
	if !strings.Contains(amount, ".") {
		cents, err := strconv.ParseInt(amount, 10, 64)
		return cents, err == nil
	}

	return ParseMajorUnits(amount, currency)
}

// ParseMajorUnits reads an amount in major units, with or without decimals:
// "49.90" and "49.9" are 4990 cents, "49" EUR is 4900 and "1200" JPY 1200.
func ParseMajorUnits(amount, currency string) (int64, bool) {
	major, err := strconv.ParseFloat(strings.TrimSpace(amount), 64)
	if err != nil || math.IsInf(major, 0) || math.IsNaN(major) {
		return 0, false
	}

	minor := math.Round(major * math.Pow10(MinorUnits(currency)))
	if minor >= math.MaxInt64 || minor < math.MinInt64 {
		return 0, false
	}

	return int64(minor), true
}
