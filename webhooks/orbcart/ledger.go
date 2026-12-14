// Package orbcart receives OrbCart's signed order events and books the money
// they move as signed deltas in Spur's order ledger.
package orbcart

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"
	"time"

	"app/pkg/events"
)

var ErrMalformed = errors.New("orbcart: the event is not one OrbCart sends")

// Event is OrbCart's CloudEvent 1.0 envelope. It never carries personal data.
type Event struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Subject     string         `json:"subject"`
	Time        time.Time      `json:"time"`
	Environment string         `json:"environment"`
	Channel     string         `json:"channel"`
	Data        jsontext.Value `json:"data"`
}

type money struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

type reference struct {
	ID string `json:"id"`
}

type data struct {
	Order      *reference `json:"order"`
	Total      *money     `json:"total"`
	Amount     *money     `json:"amount"`
	Uncaptured *money     `json:"uncaptured"`
	Whole      bool       `json:"whole"`
	Sales      *sales     `json:"sales"`
	Journey    *struct {
		Origin string `json:"origin"`
	} `json:"journey"`
}

// sales is OrbCart's split of an order's total or a refund's amount, all
// excluding tax but tax. Events told before OrbCart split them carry none.
// Its deposits and gift cards sold are no sales Spur reports: a split holding
// them leaves the parts below short of the money, so it never itemizes.
type sales struct {
	Gross     money `json:"gross"`
	Discounts money `json:"discounts"`
	Shipping  money `json:"shipping"`
	Tax       money `json:"tax"`
}

func Parse(body []byte) (Event, error) {
	var e Event
	if err := json.Unmarshal(body, &e); err != nil || e.ID == "" || e.Type == "" || e.Time.IsZero() {
		return Event{}, ErrMalformed
	}

	return e, nil
}

// Entry is the ledger delta this event books, or false when it moves no
// money Spur counts. An order books its gross total. A settled refund takes
// back captured money; a cancellation before capture, or a released Payment,
// takes off what it leaves uncaptured. OrbCart tells each cancellation by
// exactly one of them, so none is counted twice. Each is itemized when the
// event splits its money into sales. A cancellation that ended its order is
// booked even when another event takes back its money, so canceled orders
// count once, whichever way their money went.
func (e Event) Entry(siteID uint32) (events.OrderLedgerEntry, bool, error) {
	var d data
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return events.OrderLedgerEntry{}, false, ErrMalformed
	}
	if d.Order == nil {
		return events.OrderLedgerEntry{}, false, nil
	}

	entry := events.OrderLedgerEntry{
		SiteID:     siteID,
		Channel:    events.Clip(e.Channel, events.MaxChannel),
		OccurredAt: e.Time.UTC(),
		EventID:    e.ID,
		OrderKey:   events.NormalizeKey(d.Order.ID),
	}

	switch e.Type {
	case "order.created":
		if !d.Total.valid() {
			return events.OrderLedgerEntry{}, false, ErrMalformed
		}
		entry.Kind = events.OrderPlaced
		entry.Currency = d.Total.Currency
		entry.GrossCents = d.Total.Amount
		if d.Journey != nil && d.Journey.Origin == "agent" {
			entry.Surface = events.Agent
		}
	case "payment.refunded":
		if !d.Amount.valid() {
			return events.OrderLedgerEntry{}, false, ErrMalformed
		}
		entry.Kind = events.OrderRefund
		entry.Currency = d.Amount.Currency
		entry.RefundCents = -d.Amount.Amount
	case "order.canceled":
		// Told before OrbCart said what it takes off: its money follows as a
		// refund or the Payment's end.
		if d.Uncaptured == nil {
			return events.OrderLedgerEntry{}, false, nil
		}
		if !d.Uncaptured.valid() {
			return events.OrderLedgerEntry{}, false, ErrMalformed
		}
		if d.Uncaptured.Amount == 0 && !d.Whole {
			return events.OrderLedgerEntry{}, false, nil
		}
		entry.Kind = events.OrderCancel
		entry.Currency = d.Uncaptured.Currency
		entry.RefundCents = -d.Uncaptured.Amount
		entry.CancelsOrder = d.Whole
	case "payment.canceled":
		released := d.released()
		if !released.valid() {
			return events.OrderLedgerEntry{}, false, ErrMalformed
		}
		if released.Amount == 0 {
			return events.OrderLedgerEntry{}, false, nil
		}
		entry.Kind = events.OrderCancel
		entry.Currency = released.Currency
		entry.RefundCents = -released.Amount
	default:
		return events.OrderLedgerEntry{}, false, nil
	}

	d.Sales.itemize(&entry)

	if err := entry.Validate(); err != nil {
		return events.OrderLedgerEntry{}, false, errors.Join(ErrMalformed, err)
	}

	return entry, true, nil
}

// Live reports whether the event belongs to the environment the site tracks.
// A merchant's test and preview environments are not their shop's revenue.
func (e Event) Live(environment string) bool {
	return e.Environment == "" || e.Environment == environment
}

// released is what a Payment's end takes off its order that no cancellation
// told: zero where the cancellations told it. A release told before OrbCart
// said so took off its whole amount.
func (d data) released() *money {
	if d.Uncaptured == nil {
		return d.Amount
	}

	return d.Uncaptured
}

// itemize leaves the entry unitemized when the split is in another currency
// or does not add up to the money.
func (s *sales) itemize(entry *events.OrderLedgerEntry) {
	if s == nil {
		// Money that moves nothing splits into nothing, as a cancellation
		// whose money another event takes back.
		if entry.GrossCents == 0 && entry.RefundCents == 0 {
			entry.Itemize(events.Sales{})
		}
		return
	}
	for _, part := range []money{s.Gross, s.Discounts, s.Shipping, s.Tax} {
		if part.Currency != entry.Currency {
			return
		}
	}

	entry.Itemize(events.Sales{Gross: s.Gross.Amount, Discounts: s.Discounts.Amount, Shipping: s.Shipping.Amount, Tax: s.Tax.Amount})
}

func (m *money) valid() bool {
	return m != nil && m.Amount >= 0 && len(m.Currency) == 3 && m.Currency == strings.ToUpper(m.Currency)
}
