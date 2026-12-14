package ingest

import (
	"bytes"
	"encoding/json/v2"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"app/pkg/events"
)

// beacon is the tracker's batch, POSTed to /e as text/plain so browsers
// skip the CORS preflight.
type beacon struct {
	Site    string        `json:"site"`
	Sent    scalar        `json:"sent"`
	Consent *bool         `json:"consent"`
	Channel string        `json:"channel"`
	Events  []beaconEvent `json:"events"`
}

// beaconEvent's keys are also the public JS API: spur('add_to_cart',
// {sku, price, qty}) spreads its payload into one of these. Keys it does
// not know become props.
type beaconEvent struct {
	Name     string `json:"name"`
	ID       string `json:"id"`
	Time     scalar `json:"time"`
	URL      string `json:"url"`
	Referrer string `json:"referrer"`

	SKU            scalar       `json:"sku"`
	Variant        scalar       `json:"variant"`
	Category       scalar       `json:"category"`
	Brand          scalar       `json:"brand"`
	Price          scalar       `json:"price"`
	Value          scalar       `json:"value"`
	Discount       scalar       `json:"discount"`
	Shipping       scalar       `json:"shipping"`
	Tax            scalar       `json:"tax"`
	Currency       scalar       `json:"currency"`
	Qty            scalar       `json:"qty"`
	Stock          scalar       `json:"stock"`
	Coupon         scalar       `json:"coupon"`
	Step           scalar       `json:"step"`
	Payment        scalar       `json:"payment"`
	ShippingMethod scalar       `json:"shipping_method"`
	Express        scalar       `json:"express"`
	Resumed        scalar       `json:"resumed"`
	Cart           scalar       `json:"cart"`
	Lines          []beaconLine `json:"lines"`
	Surface        scalar       `json:"surface"`

	Query   scalar `json:"query"`
	Results scalar `json:"results"`
	QueryID scalar `json:"query_id"`

	TTFB    scalar `json:"ttfb"`
	LCP     scalar `json:"lcp"`
	INP     scalar `json:"inp"`
	CLS     scalar `json:"cls"`
	Engaged scalar `json:"engaged"`
	Scroll  scalar `json:"scroll"`

	Props rawProps `json:"props"`
	Extra rawProps `json:",embed"`
}

type beaconLine struct {
	SKU     scalar `json:"sku"`
	Variant scalar `json:"variant"`
	Qty     scalar `json:"qty"`
	Price   scalar `json:"price"`
}

const maxMS = math.MaxUint16

// event maps the payload onto the contract; money without a currency is
// read in the site's.
func (b beaconEvent) event(siteCurrency string) events.Event {
	currency := b.Currency.text(3)
	if currency == "" {
		currency = siteCurrency
	}

	e := events.Event{
		Name:           events.Name(b.Name),
		SKU:            b.SKU.text(events.MaxText),
		Variant:        b.Variant.text(events.MaxShort),
		Category:       b.Category.text(events.MaxText),
		Brand:          b.Brand.text(events.MaxShort),
		Stock:          b.Stock.stock(),
		PriceCents:     clampInt32(b.Price.cents(currency)),
		ValueCents:     b.Value.cents(currency),
		Discount:       clampInt32(b.Discount.cents(currency)),
		Shipping:       clampInt32(b.Shipping.cents(currency)),
		Tax:            clampInt32(b.Tax.cents(currency)),
		Quantity:       int16(b.Qty.int(math.MinInt16, math.MaxInt16)),
		CouponCode:     b.Coupon.text(events.MaxShort),
		CheckoutStep:   b.Step.text(events.MaxShort),
		Payment:        b.Payment.text(events.MaxShort),
		ShippingMethod: b.ShippingMethod.text(events.MaxShort),
		Express:        b.Express.bool(),
		ResumedCart:    b.Resumed.bool(),
		CartKey:        b.Cart.text(events.MaxShort),
		SearchQuery:    b.Query.text(4 * events.MaxSearchQueryRunes),
		SearchResults:  uint16(b.Results.int(0, math.MaxUint16)),
		SearchQueryID:  b.QueryID.text(events.MaxShort),
		Vitals:         b.vitals(),
		TTFBMillis:     uint16(b.TTFB.int(0, maxMS)),
		LCPMillis:      uint16(b.LCP.int(0, maxMS)),
		INPMillis:      uint16(b.INP.int(0, maxMS)),
		CLSMilli:       uint16(min(max(math.Round(b.CLS.float()*1000), 0), maxMS)),
		EngagedMillis:  uint32(b.Engaged.int(0, math.MaxUint32)),
		ScrollDepth:    uint8(b.Scroll.int(0, 100)),
		Props:          events.Props{},
	}
	if b.hasMoney() {
		e.Currency = currency
	}
	if !e.Name.Builtin() {
		e.ValueCents, e.Currency = measure(b.Value, b.Currency)
	}
	if b.Surface == "agent" {
		e.Surface = events.Agent
	}
	for _, line := range b.Lines[:min(len(b.Lines), events.MaxLines)] {
		e.Lines = append(e.Lines, events.Line{
			SKU:        line.SKU.text(events.MaxText),
			Variant:    line.Variant.text(events.MaxShort),
			Quantity:   int16(line.Qty.int(0, math.MaxInt16)),
			PriceCents: clampInt32(line.Price.cents(currency)),
		})
	}

	mergeProps(e.Props, b.Props)
	mergeProps(e.Props, b.Extra)

	return e
}

func (b beaconEvent) hasMoney() bool {
	return b.Price != "" || b.Value != "" || b.Discount != "" || b.Shipping != "" || b.Tax != "" || len(b.Lines) > 0
}

// measure reads a custom event's one value: money in minor units when it
// names its currency, any other measure in hundredths ("42.5" seconds is
// 4250). A custom event never borrows the site's currency.
func measure(value, currency scalar) (int64, string) {
	if code := currency.text(3); code != "" {
		return value.cents(code), code
	}

	return value.hundredths(), ""
}

// mergeProps folds custom attributes into props: keys become snake_case
// ("productName" -> "product_name"), unusable keys are skipped, and only
// the first MaxPropKeys keys in name order are kept, so a sloppy payload is
// trimmed rather than rejected.
func mergeProps(into events.Props, from rawProps) {
	// A preallocated slice, not slices.Sorted(maps.Keys(from)): the
	// iterator escapes to the heap, twice per event on the hot path.
	keys := make([]string, 0, len(from))
	for key := range from {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	for _, key := range keys {
		if len(into) >= events.MaxPropKeys {
			return
		}
		name := propKey(key)
		if name == "" || from[key] == "" {
			continue
		}
		if _, taken := into[name]; !taken {
			into[name] = from[key].text(4 * events.MaxPropValueRunes)
		}
	}
}

func propKey(key string) string {
	var b strings.Builder
	for i, r := range key {
		switch {
		case unicode.IsUpper(r):
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(unicode.ToLower(r))
		case r == '-', r == ' ', r == '.':
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}

	name := b.String()
	if !events.ValidName(name) {
		return ""
	}

	return name
}

func clampInt16(n int64) int16 {
	return int16(min(max(n, math.MinInt16), math.MaxInt16))
}

// scalar is a JSON string, number or boolean kept as text. Shops send
// values from HTML attributes as strings and from code as numbers; both
// must mean the same. Objects and arrays read as empty instead of failing
// the whole batch.
type scalar string

func (s *scalar) UnmarshalJSON(raw []byte) error {
	switch {
	case len(raw) == 0, raw[0] == '{', raw[0] == '[', bytes.Equal(raw, []byte("null")):
		*s = ""
	case raw[0] == '"':
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		*s = scalar(strings.TrimSpace(text))
	default:
		*s = scalar(raw)
	}

	return nil
}

var _ json.Unmarshaler = (*scalar)(nil)

// text returns the value cut to at most limit bytes on a UTF-8 boundary.
// vitals marks the vitals the payload measured, so a flawless layout shift
// of 0 stays apart from one the browser could not measure.
func (b beaconEvent) vitals() events.Vitals {
	var measured events.Vitals
	if b.TTFB.measured() {
		measured |= events.TTFB
	}
	if b.LCP.measured() {
		measured |= events.LCP
	}
	if b.INP.measured() {
		measured |= events.INP
	}
	if b.CLS.measured() {
		measured |= events.CLS
	}

	return measured
}

func (s scalar) text(limit int) string {
	return events.Clip(string(s), limit)
}

func (s scalar) int(lo, hi int64) int64 {
	if s == "" {
		return 0
	}

	n, err := strconv.ParseInt(string(s), 10, 64)
	if err != nil {
		f, ferr := strconv.ParseFloat(string(s), 64)
		if ferr != nil || math.IsNaN(f) {
			return 0
		}
		// Clamp before converting: a float beyond int64 converts to a
		// platform-defined value (MinInt64 on amd64).
		switch f = math.Round(f); {
		case f <= float64(lo):
			return lo
		case f >= float64(hi):
			return hi
		}
		n = int64(f)
	}

	return min(max(n, lo), hi)
}

func (s scalar) hundredths() int64 {
	f := math.Round(s.float() * 100)
	// Clamp before converting, as in int.
	switch {
	case f <= math.MinInt64:
		return math.MinInt64
	case f >= math.MaxInt64:
		return math.MaxInt64
	}

	return int64(f)
}

func (s scalar) float() float64 {
	f, err := strconv.ParseFloat(string(s), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}

	return f
}

// measured reports whether s holds a reading: a finite number of at least 0.
func (s scalar) measured() bool {
	if s == "" {
		return false
	}

	f, err := strconv.ParseFloat(string(s), 64)
	return err == nil && f >= 0 && !math.IsInf(f, 0)
}

func (s scalar) bool() bool {
	switch strings.ToLower(string(s)) {
	case "1", "true", "yes", "in", "in_stock", "instock":
		return true
	}

	return false
}

func (s scalar) stock() events.Stock {
	switch {
	case s == "":
		return events.UnknownStock
	case s.bool():
		return events.InStock
	}

	return events.OutOfStock
}

// cents reads a money amount: integers are minor units, decimals are
// major units of the currency.
func (s scalar) cents(currency string) int64 {
	if s == "" {
		return 0
	}

	cents, ok := events.ParseMinorUnits(string(s), currency)
	if !ok {
		return 0
	}

	return cents
}

func clampInt32(n int64) int32 {
	return int32(min(max(n, math.MinInt32), math.MaxInt32))
}

// rawProps is a JSON object of custom attributes; values that are not
// scalars are dropped by scalar itself.
type rawProps map[string]scalar
