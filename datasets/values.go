package datasets

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/date"

	"app/pkg/events"
)

var errAmount = errors.New("write an amount such as 1234.50 or 1.234,50.")

// parseAmount reads money the way spreadsheets write it, in major units of
// the currency: "1234.5", "1,234.50", "1.234,50" or "€ 12,30". The last
// separator is the decimal one when at most the currency's minor digits
// follow it; every other separator groups thousands. An amount with more
// decimals than the currency has is refused rather than rounded. Empty is
// 0, which removes a row.
func parseAmount(value, currency string) (int64, error) {
	value = strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) || r == '.' || r == ',' || r == '-' {
			return r
		}
		if unicode.IsSpace(r) || unicode.IsLetter(r) || unicode.Is(unicode.Sc, r) || r == '\'' {
			return -1
		}
		return r
	}, value)
	if value == "" {
		return 0, nil
	}
	if strings.HasPrefix(value, "-") {
		return 0, errors.New("amounts can't be negative.")
	}

	whole, fraction, err := splitDecimal(value, events.MinorUnits(currency))
	if err != nil {
		return 0, err
	}
	digits := events.MinorUnits(currency)
	fraction += strings.Repeat("0", digits-len(fraction))

	amount, err := strconv.ParseInt(whole+fraction, 10, 64)
	if err != nil || amount > math.MaxInt64/2 {
		return 0, errAmount
	}

	return amount, nil
}

// splitDecimal parts an amount into its whole digits and the digits after
// the decimal separator, checking that thousands come in groups of three.
func splitDecimal(value string, digits int) (whole, fraction string, err error) {
	last := strings.LastIndexAny(value, ".,")
	if last >= 0 {
		after := value[last+1:]
		if len(after) >= 1 && len(after) <= digits && !strings.Contains(value[:last], value[last:last+1]) {
			whole, fraction = value[:last], after
		} else {
			whole = value
		}
	} else {
		whole = value
	}

	if whole == "" && fraction != "" {
		whole = "0"
	}
	groups := strings.FieldsFunc(whole, func(r rune) bool { return r == '.' || r == ',' })
	if len(groups) == 0 || strings.Count(whole, ".")+strings.Count(whole, ",") != len(groups)-1 {
		return "", "", errAmount
	}
	if len(groups) > 1 {
		if strings.ContainsRune(whole, '.') && strings.ContainsRune(whole, ',') || len(groups[0]) > 3 || groups[0] == "0" {
			return "", "", fmt.Errorf("use at most %d decimals, or %w", digits, errAmount)
		}
		for _, group := range groups[1:] {
			if len(group) != 3 {
				return "", "", fmt.Errorf("use at most %d decimals, or %w", digits, errAmount)
			}
		}
	}
	if strings.ContainsAny(fraction, ".,") {
		return "", "", errAmount
	}

	return strings.Join(groups, ""), fraction, nil
}

// parseCount reads a whole number of orders, with or without thousands
// separators.
func parseCount(value string) (int64, error) {
	value = strings.TrimSpace(value)
	whole, fraction, err := splitDecimal(value, 0)
	if err != nil || fraction != "" {
		return 0, errors.New("write a whole number such as 1200.")
	}

	return strconv.ParseInt(whole, 10, 64)
}

var dayLayouts = []string{"2006-01-02", "02.01.2006", "2.1.2006"}

// parseDay reads an ISO date or a German one; slashes are refused, since
// 03/04 is March to some and April to others.
func parseDay(value string) (date.Date, error) {
	value = strings.TrimSpace(value)
	for _, layout := range dayLayouts {
		if t, err := time.Parse(layout, value); err == nil {
			return plausible(date.Of(t), value)
		}
	}

	return date.Date{}, fmt.Errorf("%q is no date. Write it as 2026-11-30 or 30.11.2026.", value)
}

var monthLayouts = []string{"2006-01", "01.2006", "1.2006", "2006-01-02", "02.01.2006"}

// parseMonth reads a month, or a day of it, as the month's first day.
func parseMonth(value string) (date.Date, error) {
	value = strings.TrimSpace(value)
	for _, layout := range monthLayouts {
		if t, err := time.Parse(layout, value); err == nil {
			day := date.Of(t)
			return plausible(date.Date{Year: day.Year, Month: day.Month, Day: 1}, value)
		}
	}

	return date.Date{}, fmt.Errorf("%q is no month. Write it as 2026-11.", value)
}

func plausible(day date.Date, value string) (date.Date, error) {
	if day.Year < 2000 || day.Year > 2100 {
		return date.Date{}, fmt.Errorf("%q is too far from today.", value)
	}

	return day, nil
}
