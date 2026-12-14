package orbcart_test

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"app/pkg/events"
	"app/webhooks/orbcart"
	"app/webhooks/orbcart/orbcarttest"
)

var now = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

const body = `{"specversion":"1.0","id":"evt_K_1","type":"order.created","source":"https://cart.test","subject":"ord_K","time":"2026-12-12T09:59:58Z","environment":"live","channel":"de","data":{"order":{"id":"ord_K","number":"1001","version":1},"total":{"amount":4990,"currency":"EUR"},"lines":[{"line":"l_1","reference":"MUG-1","quantity":1}],"journey":{"channel":"de","origin":"agent"}}}`

func delivery(signer *orbcarttest.Signer, payload string, at time.Time) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "https://spur.test/webhooks/orbcart/pk_demo", strings.NewReader(payload))
	signer.Sign(r, []byte(payload), "evt_K_1", at)

	return r
}

func keysOf(signer *orbcarttest.Signer) orbcart.KeySource {
	return func(_ context.Context, id string) (*ecdsa.PublicKey, error) {
		if id != signer.Kid {
			return nil, orbcart.ErrUnknownKey
		}

		return &signer.Key.PublicKey, nil
	}
}

func TestVerifyAcceptsOrbCartSignature(t *testing.T) {
	signer := orbcarttest.NewSigner()

	if err := orbcart.Verify(t.Context(), delivery(signer, body, now), []byte(body), keysOf(signer), now); err != nil {
		t.Fatalf("Verify = %v, want nil", err)
	}
}

func TestVerifyRefusesWhatOrbCartDidNotSign(t *testing.T) {
	signer := orbcarttest.NewSigner()
	other := orbcarttest.NewSigner()

	tests := map[string]struct {
		request func() *http.Request
		body    string
		at      time.Time
		want    error
	}{
		"changed body": {
			request: func() *http.Request { return delivery(signer, body, now) },
			body:    strings.Replace(body, "4990", "99990", 1),
			at:      now,
			want:    orbcart.ErrInvalidSignature,
		},
		"another site's path": {
			request: func() *http.Request {
				r := delivery(signer, body, now)
				r.URL.Path = "/webhooks/orbcart/pk_other"
				return r
			},
			body: body,
			at:   now,
			want: orbcart.ErrInvalidSignature,
		},
		"replayed after the window": {
			request: func() *http.Request { return delivery(signer, body, now) },
			body:    body,
			at:      now.Add(6 * time.Minute),
			want:    orbcart.ErrInvalidSignature,
		},
		"signed by an unknown key": {
			request: func() *http.Request { return delivery(other, body, now) },
			body:    body,
			at:      now,
			want:    orbcart.ErrInvalidSignature,
		},
		"made for another purpose": {
			request: func() *http.Request {
				r := delivery(signer, body, now)
				r.Header.Set("Signature-Input", strings.Replace(r.Header.Get("Signature-Input"), "orbcommerce-event", "orbcommerce-call", 1))
				return r
			},
			body: body,
			at:   now,
			want: orbcart.ErrUnsigned,
		},
		"unsigned": {
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodPost, "https://spur.test/webhooks/orbcart/pk_demo", strings.NewReader(body))
			},
			body: body,
			at:   now,
			want: orbcart.ErrUnsigned,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := orbcart.Verify(t.Context(), tt.request(), []byte(tt.body), keysOf(signer), tt.at)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Verify = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestOrdersAndRefundsBookSignedDeltas(t *testing.T) {
	tests := map[string]struct {
		event string
		books bool
		want  events.OrderLedgerEntry
	}{
		"order books its gross total": {
			event: body,
			books: true,
			want:  events.OrderLedgerEntry{Kind: events.OrderPlaced, GrossCents: 4990, Surface: events.Agent},
		},
		"refund takes money back": {
			event: `{"id":"evt_K_2","type":"payment.refunded","time":"2026-12-12T10:00:00Z","channel":"de","data":{"order":{"id":"ord_K"},"payment":"pay_K_1","amount":{"amount":1500,"currency":"EUR"},"lines":[],"shipping":false}}`,
			books: true,
			want:  events.OrderLedgerEntry{Kind: events.OrderRefund, RefundCents: -1500},
		},
		"released authorization cancels the order": {
			event: `{"id":"evt_K_3","type":"payment.canceled","time":"2026-12-12T10:00:00Z","channel":"de","data":{"order":{"id":"ord_K"},"cart":"cart_K","payment":"pay_K_1","quote":"q","method":"card","provider":"test","amount":{"amount":4990,"currency":"EUR"}}}`,
			books: true,
			want:  events.OrderLedgerEntry{Kind: events.OrderCancel, RefundCents: -4990},
		},
		"payment canceled before any order books nothing": {
			event: `{"id":"evt_K_4","type":"payment.canceled","time":"2026-12-12T10:00:00Z","channel":"de","data":{"cart":"cart_K","payment":"pay_K_1","quote":"q","method":"card","provider":"test","amount":{"amount":4990,"currency":"EUR"}}}`,
		},
		"cancellation told before OrbCart said what it takes off books nothing": {
			event: `{"id":"evt_K_5","type":"order.canceled","time":"2026-12-12T10:00:00Z","channel":"de","data":{"order":{"id":"ord_K","number":"1001","version":2},"lines":[{"line":"l_1","quantity":1}]}}`,
		},
		"partial cancellation whose money a refund takes back books nothing itself": {
			event: `{"id":"evt_K_8","type":"order.canceled","time":"2026-12-12T10:00:00Z","channel":"de","data":{"order":{"id":"ord_K","number":"1001","version":2},"lines":[{"line":"l_1","quantity":1}],"whole":false,"uncaptured":{"amount":0,"currency":"EUR"}}}`,
		},
		"cancellation before capture takes off what is no longer owed": {
			event: `{"id":"evt_K_6","type":"order.canceled","time":"2026-12-12T10:00:00Z","channel":"de","data":{"order":{"id":"ord_K","number":"1001","version":2},"lines":[{"line":"l_1","quantity":1}],"uncaptured":{"amount":4990,"currency":"EUR"}}}`,
			books: true,
			want:  events.OrderLedgerEntry{Kind: events.OrderCancel, RefundCents: -4990},
		},
		"released authorization its cancellations told books nothing": {
			event: `{"id":"evt_K_7","type":"payment.canceled","time":"2026-12-12T10:00:00Z","channel":"de","data":{"order":{"id":"ord_K"},"cart":"cart_K","payment":"pay_K_1","quote":"q","method":"card","provider":"test","amount":{"amount":4990,"currency":"EUR"},"uncaptured":{"amount":0,"currency":"EUR"}}}`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			event, err := orbcart.Parse([]byte(tt.event))
			if err != nil {
				t.Fatal(err)
			}

			got, books, err := event.Entry(7)
			if err != nil || books != tt.books {
				t.Fatalf("Entry = %v, %v, want books %v", books, err, tt.books)
			}
			if !books {
				return
			}
			if got.SiteID != 7 || got.OrderKey != "K" || got.Currency != "EUR" || got.Channel != "de" || got.EventID != event.ID {
				t.Errorf("entry identity = %+v", got)
			}
			if got.Kind != tt.want.Kind || got.GrossCents != tt.want.GrossCents || got.RefundCents != tt.want.RefundCents || got.Surface != tt.want.Surface {
				t.Errorf("entry = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestTheSplitOrbCartSendsItemizesTheEntry(t *testing.T) {
	tests := map[string]struct {
		event string
		want  events.OrderLedgerEntry
	}{
		"order": {
			event: orbcarttest.Order,
			want:  events.OrderLedgerEntry{Kind: events.OrderPlaced, GrossCents: 22787, NetCents: 18733, DiscountCents: 1410, ShippingCents: 416, TaxCents: 3638, Itemized: true},
		},
		"refund of a unit and the shipping": {
			event: orbcarttest.Refund,
			want:  events.OrderLedgerEntry{Kind: events.OrderRefund, RefundCents: -2346, NetCents: -1556, ShippingCents: -416, TaxCents: -374, Itemized: true},
		},
		"released authorization": {
			event: orbcarttest.Release,
			want:  events.OrderLedgerEntry{Kind: events.OrderCancel, RefundCents: -22787, NetCents: -18733, ShippingCents: -416, TaxCents: -3638, Itemized: true},
		},
		"deposit Spur does not report": {
			event: strings.Replace(strings.Replace(orbcarttest.Order, `"deposit":{"amount":0`, `"deposit":{"amount":100`, 1), `"total":{"amount":22787`, `"total":{"amount":22887`, 1),
			want:  events.OrderLedgerEntry{Kind: events.OrderPlaced, GrossCents: 22887},
		},
		"gift card Spur does not report": {
			event: strings.Replace(strings.Replace(orbcarttest.Order, `"giftCards":{"amount":0`, `"giftCards":{"amount":5000`, 1), `"total":{"amount":22787`, `"total":{"amount":27787`, 1),
			want:  events.OrderLedgerEntry{Kind: events.OrderPlaced, GrossCents: 27787},
		},
		"unit canceled before capture": {
			event: orbcarttest.CanceledSock,
			want:  events.OrderLedgerEntry{Kind: events.OrderCancel, RefundCents: -1851, NetCents: -1556, TaxCents: -295, Itemized: true},
		},
		"rest canceled before capture, with the shipping": {
			event: orbcarttest.CanceledRest,
			want:  events.OrderLedgerEntry{Kind: events.OrderCancel, RefundCents: -20936, NetCents: -17177, ShippingCents: -416, TaxCents: -3343, Itemized: true, CancelsOrder: true},
		},
		"paid order canceled whole, whose refund takes back the money": {
			event: orbcarttest.CanceledPaid,
			want:  events.OrderLedgerEntry{Kind: events.OrderCancel, Itemized: true, CancelsOrder: true},
		},
		"cancellation partly paid for, whose rest a refund gives back": {
			event: `{"id":"evt_S_9","type":"order.canceled","time":"2026-12-12T10:00:00Z","channel":"de","data":{"order":{"id":"ord_S","number":"NG-2026-004711","version":3},"lines":[{"line":"l_2","quantity":1}],"uncaptured":{"amount":2787,"currency":"EUR"}}}`,
			want:  events.OrderLedgerEntry{Kind: events.OrderCancel, RefundCents: -2787},
		},
		"refund told before OrbCart split it": {
			event: `{"id":"evt_S_4","type":"payment.refunded","time":"2026-12-12T10:00:00Z","channel":"de","data":{"order":{"id":"ord_S"},"payment":"pay_S_1","amount":{"amount":1500,"currency":"EUR"},"lines":[],"shipping":false}}`,
			want:  events.OrderLedgerEntry{Kind: events.OrderRefund, RefundCents: -1500},
		},
		"refund of an overpayment, which reverses no sales": {
			event: `{"id":"evt_S_5","type":"payment.refunded","time":"2026-12-12T10:00:00Z","channel":"de","data":{"order":{"id":"ord_S"},"payment":"pay_S_1","amount":{"amount":500,"currency":"EUR"},"lines":[],"shipping":false,"sales":{"gross":{"amount":0,"currency":"EUR"},"discounts":{"amount":0,"currency":"EUR"},"shipping":{"amount":0,"currency":"EUR"},"deposit":{"amount":0,"currency":"EUR"},"giftCards":{"amount":0,"currency":"EUR"},"tax":{"amount":0,"currency":"EUR"}}}}`,
			want:  events.OrderLedgerEntry{Kind: events.OrderRefund, RefundCents: -500},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			event, err := orbcart.Parse([]byte(tt.event))
			if err != nil {
				t.Fatal(err)
			}

			got, books, err := event.Entry(7)
			if err != nil || !books {
				t.Fatalf("Entry = %v, %v, want a booking", books, err)
			}
			got.SiteID, got.Channel, got.OccurredAt, got.EventID, got.OrderKey, got.Currency = 0, "", time.Time{}, "", "", ""
			if got != tt.want {
				t.Errorf("entry = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAnOrderCanceledBeforeCaptureNetsToNothing(t *testing.T) {
	var revenue, net, shipping, tax, canceled int64
	for _, payload := range []string{orbcarttest.Order, orbcarttest.CanceledSock, orbcarttest.CanceledRest, orbcarttest.Released} {
		event, err := orbcart.Parse([]byte(payload))
		if err != nil {
			t.Fatal(err)
		}
		entry, books, err := event.Entry(7)
		if err != nil {
			t.Fatalf("%s: %v", event.ID, err)
		}
		if !books {
			continue
		}
		if !entry.Itemized {
			t.Errorf("%s is not itemized", event.ID)
		}
		revenue += entry.GrossCents + entry.RefundCents
		net += entry.NetCents
		shipping += entry.ShippingCents
		tax += entry.TaxCents
		if entry.CancelsOrder {
			canceled++
		}
	}

	if revenue != 0 || net != 0 || shipping != 0 || tax != 0 {
		t.Errorf("revenue %d, net sales %d, shipping %d, tax %d left, want nothing", revenue, net, shipping, tax)
	}
	if canceled != 1 {
		t.Errorf("canceled orders = %d, want 1", canceled)
	}
}

func TestOnlyTheSitesEnvironmentCounts(t *testing.T) {
	event, err := orbcart.Parse([]byte(strings.Replace(body, `"environment":"live"`, `"environment":"test"`, 1)))
	if err != nil {
		t.Fatal(err)
	}

	if event.Live("live") || !event.Live("test") {
		t.Errorf("a test event counts for live = %v, for test = %v", event.Live("live"), event.Live("test"))
	}
}
