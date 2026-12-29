// Package orders receives the plain order message any shop can send: a few
// figures and never a customer. Shops without an adapter of their own post
// it from their code, and the Shopware plugin posts nothing else.
package orders

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"regexp"
	"time"

	"app/pkg/events"
)

type Type string

const (
	// Placed books a new order.
	Placed Type = "order"
	// Refunded takes back money the buyer had paid.
	Refunded Type = "refund"
	// Canceled ends a whole order and takes off what was never paid, or
	// nothing when a refund gives the money back.
	Canceled Type = "cancellation"
)

// Message is one thing that happened to an order. Amounts are positive and
// in minor units, so 49.90 EUR is 4990. Tax and Shipping split the total and
// come together or not at all; Shipping and Discount exclude tax.
type Message struct {
	Type     Type      `json:"type"`
	Order    string    `json:"order"`
	Time     time.Time `json:"time"`
	Currency string    `json:"currency"`
	Total    *int64    `json:"total"`
	Tax      *int64    `json:"tax"`
	Shipping *int64    `json:"shipping"`
	Discount int64     `json:"discount"`
	// Customer is a one-way hash of the shop's customer id, made with a key
	// that stays in the shop. It only tells returning buyers from new ones.
	Customer string `json:"customer"`
	Channel  string `json:"channel"`
}

var (
	orderKey = regexp.MustCompile(`^[A-Za-z0-9._:#/-]{1,64}$`)
	currency = regexp.MustCompile(`^[A-Z]{3}$`)
	customer = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Parse reads a message and refuses any field it does not know, so an email
// or an address sent by mistake fails loudly instead of arriving here.
func Parse(body []byte) (Message, error) {
	var m Message
	if err := json.Unmarshal(body, &m, json.RejectUnknownMembers(true)); err != nil {
		if unknown, ok := errors.AsType[*json.SemanticError](err); ok && errors.Is(err, json.ErrUnknownName) {
			return Message{}, fmt.Errorf("%s is not a field of an order message", unknown.JSONPointer)
		}
		return Message{}, errors.New("the body is not an order message: send a JSON object with whole numbers for amounts and an RFC 3339 time")
	}

	return m, m.validate()
}

func (m Message) validate() error {
	switch {
	case m.Type != Placed && m.Type != Refunded && m.Type != Canceled:
		return errors.New("type must be order, refund or cancellation")
	case !orderKey.MatchString(m.Order):
		return errors.New("order must be the order's number or id: up to 64 letters, digits and . _ : # / -")
	case m.Time.IsZero():
		return errors.New("time must say when it happened")
	case !currency.MatchString(m.Currency):
		return errors.New("currency must be an ISO 4217 code such as EUR")
	case m.Total == nil || *m.Total < 0:
		return errors.New("total must be a positive amount in minor units")
	case (m.Tax == nil) != (m.Shipping == nil):
		return errors.New("tax and shipping split the total together: send both or neither")
	case m.Tax != nil && (*m.Tax < 0 || *m.Shipping < 0 || *m.Tax+*m.Shipping > *m.Total):
		return errors.New("tax and shipping must be positive and fit into the total")
	case m.Discount < 0:
		return errors.New("discount must be a positive amount in minor units")
	case m.Customer != "" && !customer.MatchString(m.Customer):
		return errors.New("customer must be a hash: 64 lowercase hex digits of an HMAC-SHA256")
	}

	return nil
}

// Entry is the ledger delta a valid message books under eventID.
func (m Message) Entry(siteID uint32, eventID string) events.OrderLedgerEntry {
	entry := events.OrderLedgerEntry{
		SiteID:       siteID,
		Channel:      events.Clip(m.Channel, events.MaxChannel),
		OccurredAt:   m.Time.UTC(),
		EventID:      eventID,
		OrderKey:     events.NormalizeKey(m.Order),
		CustomerHash: customerHash(m.Customer),
		Currency:     m.Currency,
	}

	switch m.Type {
	case Placed:
		entry.Kind, entry.GrossCents = events.OrderPlaced, *m.Total
	case Refunded:
		entry.Kind, entry.RefundCents = events.OrderRefund, -*m.Total
	case Canceled:
		entry.Kind, entry.RefundCents, entry.CancelsOrder = events.OrderCancel, -*m.Total, true
	}

	switch {
	case m.Tax != nil:
		goods := *m.Total - *m.Tax - *m.Shipping
		entry.Itemize(events.Sales{Gross: goods + m.Discount, Discounts: m.Discount, Shipping: *m.Shipping, Tax: *m.Tax})
	case *m.Total == 0:
		entry.Itemize(events.Sales{})
	}

	return entry
}

func customerHash(hash string) uint64 {
	if hash == "" {
		return 0
	}
	sum, _ := hex.DecodeString(hash[:16])

	return binary.BigEndian.Uint64(sum)
}
