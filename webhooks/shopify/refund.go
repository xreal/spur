package shopify

import (
	"strings"
	"time"

	"app/pkg/events"
)

// refund holds the money a Shopify refund gave back, and what it was for.
type refund struct {
	ID           int64         `json:"id"`
	OrderID      int64         `json:"order_id"`
	CreatedAt    *time.Time    `json:"created_at"`
	ProcessedAt  *time.Time    `json:"processed_at"`
	Transactions []transaction `json:"transactions"`
	LineItems    []struct {
		Subtotal moneySet `json:"subtotal_set"`
		Tax      moneySet `json:"total_tax_set"`
	} `json:"refund_line_items"`
	ShippingLines []struct {
		Subtotal moneySet     `json:"subtotal_amount_set"`
		Line     shippingLine `json:"shipping_line"`
	} `json:"refund_shipping_lines"`
	Adjustments []struct {
		Kind   string   `json:"kind"`
		Amount moneySet `json:"amount_set"`
		Tax    moneySet `json:"tax_amount_set"`
	} `json:"order_adjustments"`
}

type transaction struct {
	Kind     string  `json:"kind"`
	Status   string  `json:"status"`
	Amount   decimal `json:"amount"`
	Currency string  `json:"currency"`
	Test     bool    `json:"test"`
}

// refunds reports whether the transaction gives money back. A pending one
// counts: some gateways settle later and send no further webhook.
func (t transaction) refunds() bool {
	return t.Kind == "refund" && (t.Status == "success" || t.Status == "pending")
}

// moneySet is an amount in the shop's currency and in the buyer's.
type moneySet struct {
	Shop  money `json:"shop_money"`
	Buyer money `json:"presentment_money"`
}

type money struct {
	Amount   decimal `json:"amount"`
	Currency string  `json:"currency_code"`
}

// entry books the money that moved, or reports false when none did: calling
// off an unpaid order also makes a refund, but its cancellation tells that.
func (r refund) entry() (events.OrderLedgerEntry, bool) {
	paid, paidCurrency := r.paidBack()
	if paid == 0 {
		return events.OrderLedgerEntry{}, false
	}

	parts := r.parts()
	entry := events.OrderLedgerEntry{
		OccurredAt:  firstTime(r.ProcessedAt, r.CreatedAt),
		OrderKey:    orderKey(r.OrderID),
		Kind:        events.OrderRefund,
		Currency:    paidCurrency,
		RefundCents: -paid,
	}
	if parts.currency != "" && parts.currency != paidCurrency {
		// The buyer paid in another currency: book what Shopify says the
		// refund is worth in the shop's, at the rate of the order...
		entry.Currency = parts.currency
		entry.RefundCents = -parts.value(paid == parts.buyerInclusive)
	}
	parts.itemize(&entry)

	return entry, true
}

func (r refund) paidBack() (amount int64, currency string) {
	for _, t := range r.Transactions {
		if t.refunds() {
			currency = strings.ToUpper(t.Currency)
			amount += t.Amount.cents(currency)
		}
	}

	return amount, currency
}

// parts is what a refund was for, in the shop's currency. Whether goods and
// shipping already include the tax is not said, so the money that moved
// decides: it equals the sum with the tax or the one without.
type parts struct {
	currency                          string
	goods, shipping, tax, shippingTax int64
	// buyerInclusive is the sum in the buyer's currency if tax is included.
	buyerInclusive int64
}

func (r refund) parts() parts {
	var p parts
	add := func(to *int64, set moneySet, sign int64) {
		if set.Shop.Currency == "" {
			return
		}
		p.currency = set.Shop.Currency
		*to += sign * set.Shop.Amount.cents(set.Shop.Currency)
		if to != &p.tax && to != &p.shippingTax {
			p.buyerInclusive += sign * set.Buyer.Amount.cents(set.Buyer.Currency)
		}
	}

	for _, line := range r.LineItems {
		add(&p.goods, line.Subtotal, 1)
		add(&p.tax, line.Tax, 1)
	}
	for _, line := range r.ShippingLines {
		add(&p.shipping, line.Subtotal, 1)
		charged := line.Line.DiscountedPrice.cents(p.currency)
		if charged > 0 {
			p.shippingTax += share(line.Line.tax(p.currency), line.Subtotal.Shop.Amount.cents(p.currency), charged)
		}
	}
	// An adjustment is negative when more money went back than the lines are
	// worth. Shopify may repeat refunded shipping as one, so that one only
	// counts where no shipping line tells it...
	for _, adjustment := range r.Adjustments {
		if adjustment.Kind != "shipping_refund" {
			add(&p.goods, adjustment.Amount, -1)
			add(&p.tax, adjustment.Tax, -1)
		} else if len(r.ShippingLines) == 0 {
			add(&p.shipping, adjustment.Amount, -1)
			add(&p.shippingTax, adjustment.Tax, -1)
		}
	}

	return p
}

func (p parts) value(taxIncluded bool) int64 {
	if taxIncluded {
		return p.goods + p.shipping
	}

	return p.goods + p.shipping + p.tax + p.shippingTax
}

func (p parts) itemize(entry *events.OrderLedgerEntry) {
	sales := events.Sales{Gross: p.goods, Shipping: p.shipping, Tax: p.tax + p.shippingTax}
	if -entry.RefundCents == p.value(true) {
		sales.Gross -= p.tax
		sales.Shipping -= p.shippingTax
	}

	entry.Itemize(sales)
}
