package shopify

import (
	"math"
	"time"

	"app/pkg/events"
)

// order holds the figures of a Shopify order, in the shop's currency and as
// they were when it was placed.
type order struct {
	ID              int64      `json:"id"`
	CreatedAt       *time.Time `json:"created_at"`
	ProcessedAt     *time.Time `json:"processed_at"`
	CancelledAt     *time.Time `json:"cancelled_at"`
	Currency        string     `json:"currency"`
	TaxesIncluded   bool       `json:"taxes_included"`
	Test            bool       `json:"test"`
	FinancialStatus string     `json:"financial_status"`

	TotalPrice          decimal `json:"total_price"`
	SubtotalPrice       decimal `json:"subtotal_price"`
	TotalLineItemsPrice decimal `json:"total_line_items_price"`
	TotalTax            decimal `json:"total_tax"`
	TotalTipReceived    decimal `json:"total_tip_received"`
	TotalOutstanding    decimal `json:"total_outstanding"`

	Customer *struct {
		ID int64 `json:"id"`
	} `json:"customer"`
	LineItems []struct {
		GiftCard bool `json:"gift_card"`
	} `json:"line_items"`
	ShippingLines []shippingLine `json:"shipping_lines"`
}

type shippingLine struct {
	DiscountedPrice decimal `json:"discounted_price"`
	IsRemoved       bool    `json:"is_removed"`
	TaxLines        []struct {
		Price decimal `json:"price"`
	} `json:"tax_lines"`
}

func (l shippingLine) tax(currency string) int64 {
	var tax int64
	for _, line := range l.TaxLines {
		tax += line.Price.cents(currency)
	}

	return tax
}

func (o order) placed() events.OrderLedgerEntry {
	entry := events.OrderLedgerEntry{
		OccurredAt: firstTime(o.ProcessedAt, o.CreatedAt),
		OrderKey:   orderKey(o.ID),
		Kind:       events.OrderPlaced,
		Currency:   o.Currency,
		GrossCents: o.revenue(),
	}
	o.itemize(&entry)

	return entry
}

// canceled takes off what the buyer never paid. Money already captured comes
// back as its own refund webhook, so it is not taken off here.
func (o order) canceled() events.OrderLedgerEntry {
	entry := events.OrderLedgerEntry{
		OccurredAt:   firstTime(o.CancelledAt),
		OrderKey:     orderKey(o.ID),
		Kind:         events.OrderCancel,
		Currency:     o.Currency,
		CancelsOrder: true,
	}

	switch o.FinancialStatus {
	case "pending", "authorized", "voided", "expired":
		entry.RefundCents = -o.revenue()
		o.itemize(&entry)
	case "partially_paid":
		entry.RefundCents = -min(o.TotalOutstanding.cents(o.Currency), o.revenue())
	default:
		entry.Itemize(events.Sales{})
	}

	return entry
}

// revenue is what the buyer pays for the order. A tip is the staff's, and
// Shopify's own total sales leave it out too.
func (o order) revenue() int64 {
	return o.TotalPrice.cents(o.Currency) - o.TotalTipReceived.cents(o.Currency)
}

// itemize splits the order's money into sales without tax. Shopify's prices
// include tax where the shop's do. A gift card sold is no sale yet, and
// duties have no place in the split, so both leave the entry unitemized.
func (o order) itemize(entry *events.OrderLedgerEntry) {
	for _, line := range o.LineItems {
		if line.GiftCard {
			return
		}
	}

	var shipping, shippingTax int64
	for _, line := range o.ShippingLines {
		if !line.IsRemoved {
			shipping += line.DiscountedPrice.cents(o.Currency)
			shippingTax += line.tax(o.Currency)
		}
	}
	tax := o.TotalTax.cents(o.Currency)
	subtotal := o.SubtotalPrice.cents(o.Currency)
	discounts := o.TotalLineItemsPrice.cents(o.Currency) - subtotal

	net := subtotal
	if o.TaxesIncluded {
		net -= tax - shippingTax
		shipping -= shippingTax
		discounts = share(discounts, net, subtotal)
	}

	entry.Itemize(events.Sales{Gross: net + discounts, Discounts: discounts, Shipping: shipping, Tax: tax})
}

// share is amount scaled by part of whole, or all of it when whole is 0.
func share(amount, part, whole int64) int64 {
	if whole == 0 {
		return amount
	}

	return int64(math.Round(float64(amount) * float64(part) / float64(whole)))
}
