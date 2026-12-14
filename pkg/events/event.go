// Package events is the canonical event contract shared by the ingest
// binary and the app. It is pure: no I/O, no framework imports.
package events

import "time"

// Event is one row of the ClickHouse events table. Money is in minor units.
type Event struct {
	SiteID       uint32
	Channel      string // optional store channel (e.g. "de", "at", "ch")
	Timestamp    time.Time
	Name         Name
	SessionID    uint64
	VisitStart   time.Time // when the session's current visit began; a pause of 30 minutes starts the next
	Firsts       Firsts
	VisitorID    uint64 // 0 in Tier 1 cookieless mode
	CustomerHash uint64 // 0 on browser events
	Consent      ConsentLevel
	Surface      Surface
	CartKey      string // the shared key K of OrbCart's cart_K / ord_K
	Path         string

	SKU            string
	Variant        string
	Category       string
	Brand          string
	Stock          Stock
	PriceCents     int32
	ValueCents     int64 // the cart or order total of a multi-line event
	Discount       int32
	Shipping       int32
	Tax            int32
	Quantity       int16
	Currency       string
	CouponCode     string
	CheckoutStep   string
	ShippingMethod string
	Payment        string
	Express        bool
	ResumedCart    bool
	Lines          []Line // the cart or order lines of a multi-line event

	Country string
	Region  string
	City    string
	ASN     uint32
	ASOrg   string

	Device         Device
	OS             string
	OSVersion      string
	Browser        string
	BrowserVersion string
	Language       string

	UTMSource      string
	UTMMedium      string
	UTMCampaign    string
	UTMContent     string
	UTMTerm        string
	ReferrerDomain string
	Acquisition    Acquisition
	ClickID        string // which ad click id arrived (gclid, fbclid, ...), never its value
	LandingPath    string // the session's entry page

	SearchQuery   string
	SearchResults uint16
	SearchQueryID string

	Vitals        Vitals // which of the four below were measured
	TTFBMillis    uint16
	LCPMillis     uint16
	INPMillis     uint16
	CLSMilli      uint16 // cumulative layout shift x 1000
	RTTMillis     uint16 // the visitor's network round trip, measured at the edge
	EngagedMillis uint32
	ScrollDepth   uint8 // percent

	Props Props
}

// Line is one product line of a cart, checkout or order event.
type Line struct {
	SKU        string
	Variant    string
	Quantity   int16
	PriceCents int32
}

const MaxLines = 50

// Normalize applies the contract's bounds before an event may be stored.
// It rejects what cannot be repaired and repairs what can.
func (e *Event) Normalize() error {
	if !ValidName(string(e.Name)) {
		return ErrInvalidName
	}

	props, err := BoundProps(e.Props)
	if err != nil {
		return err
	}

	e.Props = props
	e.CartKey = NormalizeKey(e.CartKey)
	e.clipText()
	e.SearchQuery = MaskSearchQuery(e.SearchQuery)
	e.Path = MaskPath(e.Path)
	e.LandingPath = MaskPath(e.LandingPath)
	e.Currency = normalizeCurrency(e.Currency)
	e.ScrollDepth = min(e.ScrollDepth, 100)

	if len(e.Lines) > MaxLines {
		e.Lines = e.Lines[:MaxLines]
	}
	for i := range e.Lines {
		e.Lines[i].Quantity = max(e.Lines[i].Quantity, 1)
	}
	if e.SKU != "" && e.Quantity <= 0 && e.Name.movesUnits() {
		e.Quantity = 1
	}

	return nil
}

func normalizeCurrency(code string) string {
	if len(code) != 3 {
		return ""
	}

	upper := []byte(code)
	for i, c := range upper {
		switch {
		case c >= 'A' && c <= 'Z':
		case c >= 'a' && c <= 'z':
			upper[i] = c - 'a' + 'A'
		default:
			return ""
		}
	}

	return string(upper)
}
