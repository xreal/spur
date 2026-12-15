// Package shopify books the money of Shopify's order webhooks. Shopify sends
// whole orders, customer included, unless an app's subscription asks for
// less; either way only the figures below are read and the rest is dropped.
package shopify

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"app/pkg/events"
)

const (
	topicHeader     = "X-Shopify-Topic"
	signatureHeader = "X-Shopify-Hmac-Sha256"
	testHeader      = "X-Shopify-Test"
)

const (
	orderCreated  = "orders/create"
	orderCanceled = "orders/cancelled"
	refundCreated = "refunds/create"
)

var (
	ErrInvalidSignature = errors.New("shopify: the webhook's signature does not hold")
	ErrMalformed        = errors.New("shopify: the webhook is not one Shopify sends")
)

// Verify proves Shopify signed the body with the secret of the store's
// webhooks or of its app.
func Verify(secret string, header http.Header, body []byte) error {
	presented, err := base64.StdEncoding.DecodeString(header.Get(signatureHeader))
	if err != nil {
		return ErrInvalidSignature
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	if !hmac.Equal(presented, mac.Sum(nil)) {
		return ErrInvalidSignature
	}

	return nil
}

// Event is what one webhook books. Entry is nil when it moves no money Spur
// counts.
type Event struct {
	// ID names the order's change, not the delivery, so a store whose admin
	// and app both send it still books it once.
	ID string
	// Test marks an order placed with Shopify's test payments.
	Test bool
	// Customer is Shopify's id of the buyer, 0 when unknown.
	Customer int64
	Entry    *events.OrderLedgerEntry
}

// Parse reads a verified delivery. Topics that move no money and the sample
// Shopify's admin sends on request are events without an entry.
func Parse(header http.Header, body []byte) (Event, error) {
	topic := header.Get(topicHeader)
	if header.Get(testHeader) == "true" {
		return Event{}, nil
	}

	switch topic {
	case orderCreated, orderCanceled:
		return parseOrder(topic, body)
	case refundCreated:
		return parseRefund(body)
	default:
		return Event{}, nil
	}
}

func parseOrder(topic string, body []byte) (Event, error) {
	var o order
	if err := json.Unmarshal(body, &o); err != nil || o.ID == 0 || o.TotalPrice == "" || !validCurrency(o.Currency) {
		return Event{}, ErrMalformed
	}

	entry := o.placed()
	if topic == orderCanceled {
		entry = o.canceled()
	}

	event := Event{ID: eventID(topic, o.ID), Test: o.Test, Entry: &entry}
	if o.Customer != nil {
		event.Customer = o.Customer.ID
	}

	return event.valid()
}

func parseRefund(body []byte) (Event, error) {
	var r refund
	if err := json.Unmarshal(body, &r); err != nil || r.ID == 0 || r.OrderID == 0 {
		return Event{}, ErrMalformed
	}

	event := Event{
		ID:   eventID(refundCreated, r.ID),
		Test: slices.ContainsFunc(r.Transactions, func(t transaction) bool { return t.Test }),
	}
	entry, moved := r.entry()
	if !moved {
		return event, nil
	}
	event.Entry = &entry

	return event.valid()
}

func (e Event) valid() (Event, error) {
	e.Entry.EventID = e.ID
	if e.Entry.OccurredAt.IsZero() {
		return Event{}, ErrMalformed
	}
	if err := e.Entry.Validate(); err != nil {
		return Event{}, errors.Join(ErrMalformed, err)
	}

	return e, nil
}

func eventID(topic string, id int64) string {
	return "shopify:" + topic + ":" + strconv.FormatInt(id, 10)
}

func orderKey(id int64) string {
	return strconv.FormatInt(id, 10)
}

func validCurrency(code string) bool {
	return len(code) == 3 && code == strings.ToUpper(code)
}

// firstTime is the first of the times that is set.
func firstTime(times ...*time.Time) time.Time {
	for _, t := range times {
		if t != nil {
			return t.UTC()
		}
	}

	return time.Time{}
}
