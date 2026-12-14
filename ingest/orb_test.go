package ingest

import (
	"net/http"
	"testing"

	"app/pkg/events"
)

// A batch as @orbcommerce/storefront-events' toEndpoint posts it, built
// from OrbCart's lineFact, cartFact and orderedFact shapes.
const orbJourney = `[
 {"id":"sev_1","time":"2026-12-11T09:59:50.000Z","sequence":1,"source":"storefront","type":"product_list.viewed",
  "data":{"list":"category:shoes","products":[{"reference":"SKU-1","title":"Trail","price":{"amount":8990,"currency":"EUR"}},{"reference":"SKU-2","title":"Road","price":{"amount":7990,"currency":"EUR"}}]}},
 {"id":"sev_2","time":"2026-12-11T09:59:52.000Z","sequence":2,"source":"storefront","type":"product.viewed",
  "data":{"reference":"SKU-1","title":"Trail","price":{"amount":8990,"currency":"EUR"}}},
 {"id":"sev_3","time":"2026-12-11T09:59:54.000Z","sequence":3,"source":"storefront","type":"cart.line_added","subject":"cart_01JAZ",
  "data":{"line":"ln_1","reference":"SKU-1","quantity":2,"title":"Trail","price":{"amount":8990,"currency":"EUR"},"brand":"Acme","category":"Shoes","variant":"42"}},
 {"id":"sev_4","time":"2026-12-11T09:59:55.000Z","sequence":4,"source":"storefront","type":"cart.line_changed","subject":"cart_01JAZ",
  "data":{"line":"ln_1","reference":"SKU-1","from":2,"to":1}},
 {"id":"sev_5","time":"2026-12-11T09:59:56.000Z","sequence":5,"source":"storefront","type":"checkout.started","subject":"cart_01JAZ",
  "data":{"lines":[{"line":"ln_1","reference":"SKU-1","quantity":1,"price":{"amount":8990,"currency":"EUR"},"net":{"amount":7555,"currency":"EUR"}}],"total":{"amount":8990,"currency":"EUR"},"coupon":"WINTER10"}},
 {"id":"sev_6","time":"2026-12-11T09:59:57.000Z","sequence":6,"source":"storefront","type":"checkout.payment_failed","subject":"cart_01JAZ",
  "data":{"outcome":"canceled"}},
 {"id":"sev_7","time":"2026-12-11T09:59:58.000Z","sequence":7,"source":"storefront","type":"checkout.ordered","subject":"cart_01JAZ","environment":"live",
  "data":{"order":"ord_01JAZ","number":"NG-2026-000123","lines":[{"line":"ln_1","reference":"SKU-1","quantity":1,"net":{"amount":7555,"currency":"EUR"}}],
          "total":{"amount":8990,"currency":"EUR"},"tax":{"amount":1435,"currency":"EUR"},"shipping":{"amount":490,"currency":"EUR"}}},
 {"id":"sev_8","time":"2026-12-11T09:59:59.000Z","sequence":8,"source":"storefront","type":"ui.rejected","part":"address","path":["checkout","address"],
  "data":{"fields":["postal_code"]}},
 {"id":"sev_9","time":"2026-12-11T10:00:00.000Z","sequence":9,"source":"storefront","type":"wishlist.saved","data":{"reference":"SKU-2","placement":"pdp"}}
]`

func TestOrbStorefrontEventsMapOntoTheTaxonomy(t *testing.T) {
	shop := newShop(t)
	w := shop.post("/e/orb?site=pk_shop&channel=de", orbJourney, header("Content-Type", "application/json"), header("Origin", "https://shop.example"))

	expectStatus(t, w, http.StatusNoContent)
	if w.Header().Get("Access-Control-Allow-Origin") != "https://shop.example" {
		t.Error("the response lacks CORS, so the storefront would treat it as failed and retry")
	}

	got := shop.sink.all()
	names := make([]events.Name, len(got))
	for i, e := range got {
		names[i] = e.Name
	}
	want := []events.Name{events.ListView, events.ProductView, events.AddToCart, events.RemoveFromCart, events.BeginCheckout, events.PaymentFailed, events.Purchase, events.UIRejected, "wishlist_saved"}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names = %v, want %v", names, want)
		}
	}

	list, added, changed, purchase, rejected, custom := got[0], got[2], got[3], got[6], got[7], got[8]
	if len(list.Lines) != 2 || list.Props["list"] != "category:shoes" {
		t.Errorf("list view: lines=%+v props=%v", list.Lines, list.Props)
	}
	if added.SKU != "SKU-1" || added.Quantity != 2 || added.PriceCents != 8990 || added.Brand != "Acme" || added.CartKey != "01JAZ" || added.Channel != "de" {
		t.Errorf("add to cart: %+v", added)
	}
	if changed.Quantity != 1 || changed.SKU != "SKU-1" {
		t.Errorf("a line going from 2 to 1 removes one unit: %+v", changed)
	}
	if purchase.CartKey != "01JAZ" || purchase.ValueCents != 8990 || purchase.Tax != 1435 || purchase.Shipping != 490 {
		t.Errorf("purchase: key=%q value=%d tax=%d shipping=%d", purchase.CartKey, purchase.ValueCents, purchase.Tax, purchase.Shipping)
	}
	if line := purchase.Lines[0]; line.SKU != "SKU-1" || line.PriceCents != 7555 {
		t.Errorf("a line with only its net total keeps the net unit price: %+v", line)
	}
	if rejected.Props["fields"] != "postal_code" || rejected.Props["scope"] != "checkout/address" {
		t.Errorf("rejection props = %v", rejected.Props)
	}
	if custom.Props["placement"] != "pdp" {
		t.Errorf("custom props = %v", custom.Props)
	}
	if !got[8].Timestamp.Equal(testNow) || !got[0].Timestamp.Equal(testNow.Add(-10e9)) {
		t.Errorf("times: first %v, last %v", got[0].Timestamp, got[8].Timestamp)
	}
	if got[0].SessionID == 0 || got[0].SessionID != got[8].SessionID || got[0].VisitorID != 0 {
		t.Error("orb events must share one cookieless session")
	}
}

func TestOrbRetriesAreDeduplicatedByID(t *testing.T) {
	shop := newShop(t)
	shop.post("/e/orb?site=pk_shop", orbJourney)
	first := len(shop.sink.all())
	expectStatus(t, shop.post("/e/orb?site=pk_shop", orbJourney), http.StatusNoContent)

	if again := len(shop.sink.all()); again != first {
		t.Fatalf("a retried batch added %d events", again-first)
	}
}

func TestOrbRetriesAfterAFullBufferAreStored(t *testing.T) {
	shop := newShop(t)
	shop.sink.full = true
	expectStatus(t, shop.post("/e/orb?site=pk_shop", orbJourney), http.StatusServiceUnavailable)

	shop.sink.full = false
	expectStatus(t, shop.post("/e/orb?site=pk_shop", orbJourney), http.StatusNoContent)
	if len(shop.sink.all()) == 0 {
		t.Fatal("the retry of a refused batch was dropped as a duplicate")
	}
}

func TestOrbTestAndPreviewEnvironmentsAreNotTraffic(t *testing.T) {
	shop := newShop(t)
	shop.post("/e/orb?site=pk_shop", `[
		{"id":"t1","time":"2026-12-11T10:00:00Z","type":"product.viewed","environment":"test","data":{"reference":"A"}},
		{"id":"t2","time":"2026-12-11T10:00:00Z","type":"product.viewed","environment":"preview-redesign","data":{"reference":"A"}}]`)

	if n := len(shop.sink.all()); n != 0 {
		t.Fatalf("stored %d test events", n)
	}
	if shop.server.Stats().Dropped(dropNotLive) != 2 {
		t.Error("test traffic was not counted")
	}
}

func TestOrbPreflightIsAnsweredForTheShopsOrigin(t *testing.T) {
	shop := newShop(t)

	ok := serve(shop, httptestRequest(http.MethodOptions, "/e/orb?site=pk_shop", header("Origin", "https://shop.example")))
	expectStatus(t, ok, http.StatusNoContent)
	if ok.Header().Get("Access-Control-Allow-Origin") != "https://shop.example" || ok.Header().Get("Access-Control-Allow-Headers") != "Content-Type" {
		t.Errorf("preflight headers = %v", ok.Header())
	}

	foreign := serve(shop, httptestRequest(http.MethodOptions, "/e/orb?site=pk_shop", header("Origin", "https://evil.example")))
	expectStatus(t, foreign, http.StatusForbidden)
}
