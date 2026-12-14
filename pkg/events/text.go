package events

import "unicode/utf8"

// Text limits in bytes. Every adapter's strings pass through Normalize, so
// no source can bloat a LowCardinality dictionary or a row.
const (
	MaxText    = 256
	MaxShort   = 64
	MaxPath    = 1024
	MaxUTM     = 128
	MaxChannel = 32
)

// Clip cuts s to at most limit bytes without splitting a UTF-8 sequence.
func Clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}

	return s[:limit]
}

func (e *Event) clipText() {
	for _, field := range [...]struct {
		value *string
		limit int
	}{
		{&e.Channel, MaxChannel}, {&e.CartKey, MaxShort}, {&e.Path, MaxPath}, {&e.LandingPath, MaxPath},
		{&e.SKU, MaxText}, {&e.Variant, MaxShort}, {&e.Category, MaxText}, {&e.Brand, MaxShort},
		{&e.CouponCode, MaxShort}, {&e.CheckoutStep, MaxShort}, {&e.ShippingMethod, MaxShort}, {&e.Payment, MaxShort},
		{&e.Region, MaxShort}, {&e.City, MaxShort}, {&e.ASOrg, MaxText},
		{&e.OS, MaxShort}, {&e.OSVersion, MaxShort}, {&e.Browser, MaxShort}, {&e.BrowserVersion, MaxShort}, {&e.Language, MaxShort},
		{&e.UTMSource, MaxUTM}, {&e.UTMMedium, MaxUTM}, {&e.UTMCampaign, MaxUTM}, {&e.UTMContent, MaxUTM}, {&e.UTMTerm, MaxUTM},
		{&e.ReferrerDomain, MaxText}, {&e.ClickID, MaxShort}, {&e.SearchQueryID, MaxShort},
	} {
		*field.value = Clip(*field.value, field.limit)
	}
	for i := range e.Lines {
		e.Lines[i].SKU = Clip(e.Lines[i].SKU, MaxText)
		e.Lines[i].Variant = Clip(e.Lines[i].Variant, MaxShort)
	}
}
