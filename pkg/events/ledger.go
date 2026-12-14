package events

import (
	"errors"
	"time"
)

type LedgerKind int8

// The numeric values match the Enum8 in clickhouse/migrations.
const (
	OrderPlaced LedgerKind = 0
	OrderRefund LedgerKind = 1
	OrderCancel LedgerKind = 2
)

var (
	ErrMissingEventID = errors.New("events: ledger entry needs the webhook event id")
	ErrOrderSign      = errors.New("events: an order books non-negative amounts and no refund")
	ErrReversalSign   = errors.New("events: a refund or cancellation books no gross and a non-positive refund")
	ErrSalesMismatch  = errors.New("events: an itemized entry's sales add up to its money, an unitemized one books none")
	ErrCancelsOrder   = errors.New("events: only a cancellation cancels an order")
)

// OrderLedgerEntry is one append-only row of order_ledger. Every amount is
// a signed delta in minor units, so retries deduplicated upstream, partial
// refunds and out-of-order deliveries always sum to exact revenue after refunds:
//
//	revenue after refunds = sum(GrossCents) + sum(RefundCents)
//
// An itemized entry also splits its money into Sales: NetCents, ShippingCents
// and TaxCents add up to exactly GrossCents + RefundCents. Old entries and
// shops that don't tell the split stay unitemized and book none of it.
type OrderLedgerEntry struct {
	SiteID       uint32
	Channel      string // optional store channel (e.g. "de", "at", "ch")
	OccurredAt   time.Time
	EventID      string // the provider's delivery id; also the insert deduplication token
	OrderKey     string
	Kind         LedgerKind
	CustomerHash uint64
	Returning    bool
	Surface      Surface
	Currency     string

	GrossCents    int64 // what the buyer pays for an order, tax and shipping included; not Sales.Gross
	TaxCents      int64
	NetCents      int64
	ShippingCents int64
	DiscountCents int64
	RefundCents   int64
	Itemized      bool

	// CancelsOrder marks the cancellation that ended its order, every unit
	// canceled, whichever entry took back its money; canceled orders count it.
	CancelsOrder bool
}

// Sales is an order's or a reversal's money the way merchants report it, in
// Shopify's terms and positive minor units: the goods before discounts, what
// the discounts took off them, the shipping after its own discounts, and the
// tax on all of it. Only Tax includes tax.
type Sales struct {
	Gross     int64
	Discounts int64
	Shipping  int64
	Tax       int64
}

func (s Sales) net() int64 {
	return s.Gross - s.Discounts
}

func (s Sales) total() int64 {
	return s.net() + s.Shipping + s.Tax
}

// Itemize books the sales the entry's money splits into. A reversal gives
// back goods after their discounts, so it books their net value as returns.
// Sales that don't add up to exactly the entry's money, such as a shop's
// deposits or a refund of an overpayment, leave the entry unitemized: its
// period then shows no net sales rather than wrong ones.
func (e *OrderLedgerEntry) Itemize(s Sales) bool {
	if s.Gross < 0 || s.Discounts < 0 || s.Discounts > s.Gross || s.Shipping < 0 || s.Tax < 0 || s.total() != e.GrossCents-e.RefundCents {
		return false
	}

	e.NetCents, e.DiscountCents, e.ShippingCents, e.TaxCents = s.net(), s.Discounts, s.Shipping, s.Tax
	if e.Kind != OrderPlaced {
		e.NetCents, e.DiscountCents, e.ShippingCents, e.TaxCents = -s.net(), 0, -s.Shipping, -s.Tax
	}
	e.Itemized = true

	return true
}

func (e OrderLedgerEntry) Validate() error {
	if e.EventID == "" {
		return ErrMissingEventID
	}

	if e.Kind == OrderPlaced {
		if e.GrossCents < 0 || e.TaxCents < 0 || e.NetCents < 0 || e.ShippingCents < 0 || e.DiscountCents < 0 || e.RefundCents != 0 {
			return ErrOrderSign
		}
	} else if e.GrossCents != 0 || e.RefundCents > 0 || e.TaxCents > 0 || e.NetCents > 0 || e.ShippingCents > 0 || e.DiscountCents != 0 {
		return ErrReversalSign
	}

	if e.CancelsOrder && e.Kind != OrderCancel {
		return ErrCancelsOrder
	}

	if e.Itemized && e.NetCents+e.ShippingCents+e.TaxCents != e.GrossCents+e.RefundCents ||
		!e.Itemized && (e.NetCents != 0 || e.ShippingCents != 0 || e.TaxCents != 0 || e.DiscountCents != 0) {
		return ErrSalesMismatch
	}

	return nil
}
