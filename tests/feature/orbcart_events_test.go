package feature_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/pkg/events"
	"app/services"
	"app/tests"
	"app/webhooks/orbcart/orbcarttest"
)

type fakeLedger struct {
	services.Analytics
	fail    bool
	tokens  []string
	entries []events.OrderLedgerEntry
}

func (f *fakeLedger) RecordLedger(_ context.Context, token string, entries []events.OrderLedgerEntry) error {
	f.tokens = append(f.tokens, token)
	if f.fail {
		return errors.New("clickhouse is down")
	}
	f.entries = append(f.entries, entries...)

	return nil
}

func (f *fakeLedger) Close() error { return nil }

const orderCreated = `{"specversion":"1.0","id":"evt_K_1","type":"order.created","source":"http://cart.test","subject":"ord_K","time":"2026-12-12T09:59:58Z","environment":"live","channel":"de","data":{"order":{"id":"ord_K","number":"1001","version":1},"total":{"amount":4990,"currency":"EUR"},"lines":[{"line":"l_1","reference":"MUG-1","quantity":1}]}}`

const paymentRefunded = `{"specversion":"1.0","id":"evt_K_2","type":"payment.refunded","source":"http://cart.test","subject":"ord_K","time":"2026-12-12T11:00:00Z","environment":"live","channel":"de","data":{"order":{"id":"ord_K","number":"1001","version":2},"payment":"pay_K_1","amount":{"amount":1500,"currency":"EUR"},"lines":[],"shipping":false}}`

type orbcartShop struct {
	t      *testing.T
	client *laraveltest.Client
	signer *orbcarttest.Signer
	ledger *fakeLedger
}

func newOrbCartShop(t *testing.T) *orbcartShop {
	signer := orbcarttest.NewSigner()
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(signer.JWKS())
	}))
	t.Cleanup(jwks.Close)

	client := tests.New(t)
	ledger := &fakeLedger{}
	services.From(client.Context()).Analytics = ledger

	ctx := client.Context()
	must(t, db.Table("organizations").Insert(ctx, db.Values{"id": 1, "name": "Clay & Crema"}))
	must(t, db.Table("sites").Insert(ctx, db.Values{"id": 1, "organization_id": 1, "name": "Demo", "domain": "localhost", "public_key": "pk_demo"}))
	must(t, db.Table("webhook_endpoints").Insert(ctx, db.Values{"site_id": 1, "provider": "orbcart", "jwks_url": jwks.URL + "/.well-known/jwks.json"}))

	return &orbcartShop{t: t, client: client, signer: signer, ledger: ledger}
}

func (s *orbcartShop) deliver(payload string) *webtest.Response {
	eventID := strings.Split(strings.Split(payload, `"id":"`)[1], `"`)[0]
	r := httptest.NewRequest(http.MethodPost, "http://spur.test/webhooks/orbcart/pk_demo", strings.NewReader(payload))
	s.signer.Sign(r, []byte(payload), eventID, time.Now())

	return s.client.Do(r)
}

func (s *orbcartShop) outbox() int {
	count, err := db.Table("webhook_outbox").Count(s.client.Context())
	must(s.t, err)

	return count
}

func TestOrbCartOrdersAreBookedOnceEach(t *testing.T) {
	shop := newOrbCartShop(t)

	shop.deliver(orderCreated).AssertNoContent()
	shop.deliver(orderCreated).AssertNoContent()
	shop.deliver(paymentRefunded).AssertNoContent()

	if got := shop.outbox(); got != 2 {
		t.Fatalf("outbox rows = %d, want 2: a redelivery books nothing", got)
	}

	must(t, actions.FlushLedger(shop.client.Context()))
	var net int64
	for _, e := range shop.ledger.entries {
		net += e.GrossCents + e.RefundCents
	}
	if net != 4990-1500 {
		t.Errorf("net revenue = %d, want %d", net, 4990-1500)
	}
}

func TestOrbCartDeliveriesNeedTheirSignature(t *testing.T) {
	shop := newOrbCartShop(t)
	r := httptest.NewRequest(http.MethodPost, "http://spur.test/webhooks/orbcart/pk_demo", strings.NewReader(orderCreated))
	shop.signer.Sign(r, []byte(strings.Replace(orderCreated, "4990", "1", 1)), "evt_K_1", time.Now())

	shop.client.Do(r).AssertUnauthorized()
	if got := shop.outbox(); got != 0 {
		t.Fatalf("outbox rows = %d, want 0", got)
	}
}

func TestOrbCartTestEnvironmentStaysOutOfALiveSite(t *testing.T) {
	shop := newOrbCartShop(t)

	shop.deliver(strings.Replace(orderCreated, `"environment":"live"`, `"environment":"test"`, 1)).AssertNoContent()

	if got := shop.outbox(); got != 0 {
		t.Fatalf("outbox rows = %d, want 0", got)
	}
}

func TestLedgerFlushRetriesTheSameBatch(t *testing.T) {
	shop := newOrbCartShop(t)
	shop.deliver(orderCreated).AssertNoContent()

	shop.ledger.fail = true
	if err := actions.FlushLedger(shop.client.Context()); err == nil {
		t.Fatal("FlushLedger succeeded while ClickHouse was down")
	}
	shop.deliver(paymentRefunded).AssertNoContent()
	shop.ledger.fail = false
	must(t, actions.FlushLedger(shop.client.Context()))

	tokens := shop.ledger.tokens
	if len(tokens) != 3 || tokens[0] != tokens[1] || tokens[1] == tokens[2] {
		t.Fatalf("tokens = %v, want the failed batch resent under its token, then a new batch", tokens)
	}
	if len(shop.ledger.entries) != 2 {
		t.Errorf("entries flushed = %d, want 2", len(shop.ledger.entries))
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
