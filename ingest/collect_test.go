package ingest

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"app/pkg/events"
)

func TestALandingPageViewCarriesItsWholeContext(t *testing.T) {
	shop := newShop(t)

	w := shop.post("/e", `{"site":"pk_shop","sent":1765400010000,"events":[{
		"name":"page_view","time":1765400008000,
		"url":"https://shop.example/schuhe/rot?utm_source=Google&utm_medium=cpc&utm_campaign=Winter%20Sale&gclid=abc123",
		"referrer":"https://www.google.de/","ttfb":182}]}`)

	expectStatus(t, w, http.StatusNoContent)
	e := shop.sink.last(t)

	if e.SiteID != 1 || e.Name != events.PageView || e.Path != "/schuhe/rot" || e.TTFBMillis != 182 {
		t.Errorf("basics: %+v", e)
	}
	if e.UTMSource != "google" || e.UTMMedium != "cpc" || e.UTMCampaign != "Winter Sale" || e.ReferrerDomain != "google.de" {
		t.Errorf("campaign: source=%q medium=%q campaign=%q referrer=%q", e.UTMSource, e.UTMMedium, e.UTMCampaign, e.ReferrerDomain)
	}
	if e.Acquisition != events.PaidSearch || e.ClickID != "gclid" || e.LandingPath != "/schuhe/rot" {
		t.Errorf("acquisition=%q click=%q landing=%q", e.Acquisition, e.ClickID, e.LandingPath)
	}
	if e.Device != events.Desktop || e.Browser != "Chrome" || e.BrowserVersion != "131" || e.OS != "macOS" || e.Language != "de-DE" {
		t.Errorf("client: %v %q %q %q %q", e.Device, e.Browser, e.BrowserVersion, e.OS, e.Language)
	}
	if want := testNow.Add(-2 * time.Second); !e.Timestamp.Equal(want) {
		t.Errorf("timestamp = %v, want server time minus the 2s the event waited: %v", e.Timestamp, want)
	}
	if strings.Contains(fmt.Sprintf("%+v", e), "abc123") {
		t.Error("the click id's value was stored")
	}
}

func TestLaterPagesKeepTheSessionsEntrySource(t *testing.T) {
	shop := newShop(t)
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"page_view","url":"https://shop.example/?utm_source=newsletter&utm_medium=email","referrer":""}]}`)
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"add_to_cart","url":"https://shop.example/p/1","sku":"SKU-1"}]}`)

	e := shop.sink.last(t)
	if e.UTMSource != "newsletter" || e.Acquisition != events.Email || e.LandingPath != "/" {
		t.Fatalf("add_to_cart lost its session's source: source=%q acquisition=%q landing=%q", e.UTMSource, e.Acquisition, e.LandingPath)
	}
}

func TestEventsOnTheLandingPageKeepItsReferrer(t *testing.T) {
	shop := newShop(t)
	landing := "https://shop.example/p/tee?utm_source=brand&utm_campaign=fall"
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"page_view","url":"`+landing+`","referrer":"https://mail.google.com/"}]}`)
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"product_view","url":"`+landing+`","sku":"TEE"}]}`)

	e := shop.sink.last(t)
	if e.ReferrerDomain != "mail.google.com" || e.Acquisition != events.Email {
		t.Fatalf("the product view rewrote the arrival: referrer=%q acquisition=%q", e.ReferrerDomain, e.Acquisition)
	}
}

func TestAbsurdNumbersAreClampedNotWrapped(t *testing.T) {
	shop := newShop(t)
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"purchase","url":"https://shop.example/done",
		"sku":"A","qty":"1e20","price":"1.0e20","value":"1.0e30","engaged":"-1e300"}]}`)

	e := shop.sink.last(t)
	if e.Quantity != math.MaxInt16 || e.PriceCents != 0 || e.ValueCents != 0 || e.EngagedMillis != 0 {
		t.Fatalf("qty=%d price=%d value=%d engaged=%d", e.Quantity, e.PriceCents, e.ValueCents, e.EngagedMillis)
	}
}

func TestOnlyVitalsTheBrowserMeasuredAreMarkedMeasured(t *testing.T) {
	shop := newShop(t)
	shop.post("/e", `{"site":"pk_shop","events":[
		{"name":"engagement","url":"https://shop.example/","lcp":1840,"cls":0,"engaged":4000},
		{"name":"engagement","url":"https://shop.example/","inp":"-5","cls":"n/a","ttfb":"Infinity"},
		{"name":"engagement","url":"https://shop.example/","inp":"96.4","cls":"0.12"}]}`)

	got := shop.sink.all()
	want := []events.Vitals{events.LCP | events.CLS, 0, events.INP | events.CLS}
	for i, e := range got {
		if e.Vitals != want[i] {
			t.Errorf("%d. marked %04b, want %04b", i+1, e.Vitals, want[i])
		}
	}
	if got[0].CLSMilli != 0 || got[0].LCPMillis != 1840 || got[2].CLSMilli != 120 || got[2].INPMillis != 96 {
		t.Errorf("readings: %+v", got)
	}
}

func TestCommercePayloadsAcceptHowShopsWriteValues(t *testing.T) {
	shop := newShop(t)
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"add_to_cart","url":"https://shop.example/p/1",
		"sku":12345,"price":"49.90","qty":"2","stock":"1","variant":"L-BLK","productName":"Trail shoe","props":{"size_guide":true}}]}`)

	e := shop.sink.last(t)
	if e.SKU != "12345" || e.PriceCents != 4990 || e.Quantity != 2 || e.Stock != events.InStock || e.Currency != "EUR" {
		t.Errorf("sku=%q price=%d qty=%d stock=%v currency=%q", e.SKU, e.PriceCents, e.Quantity, e.Stock, e.Currency)
	}
	if e.Props["product_name"] != "Trail shoe" || e.Props["size_guide"] != "true" {
		t.Errorf("props = %v", e.Props)
	}
}

func TestACustomEventsValueIsMoneyOnlyWithACurrency(t *testing.T) {
	shop := newShop(t)
	shop.post("/e", `{"site":"pk_shop","events":[
		{"name":"configurator_done","value":42.5},
		{"name":"quote_request","value":"1250.00","currency":"usd"},
		{"name":"purchase","value":"49.90"}]}`)

	got := shop.sink.all()
	measured, money, purchase := got[0], got[1], got[2]
	if measured.ValueCents != 4250 || measured.Currency != "" {
		t.Errorf("a measure without currency: value=%d currency=%q, want hundredths and none", measured.ValueCents, measured.Currency)
	}
	if money.ValueCents != 125000 || money.Currency != "USD" {
		t.Errorf("money: value=%d currency=%q", money.ValueCents, money.Currency)
	}
	if purchase.ValueCents != 4990 || purchase.Currency != "EUR" {
		t.Errorf("a purchase still pays in the site's currency: value=%d currency=%q", purchase.ValueCents, purchase.Currency)
	}
}

func TestPurchasesKeepTheirLines(t *testing.T) {
	shop := newShop(t)
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"purchase","url":"https://shop.example/thanks","currency":"JPY",
		"value":"5400.0","lines":[{"sku":"A","qty":2,"price":1200},{"sku":"B","price":3000}]}]}`)

	e := shop.sink.last(t)
	if e.ValueCents != 5400 || e.Currency != "JPY" || len(e.Lines) != 2 {
		t.Fatalf("value=%d currency=%q lines=%+v", e.ValueCents, e.Currency, e.Lines)
	}
	if e.Lines[1].Quantity != 1 {
		t.Errorf("a line without qty counts one unit, got %d", e.Lines[1].Quantity)
	}
}

func TestBatchesAreRefusedForTheRightReasons(t *testing.T) {
	shop := newShop(t)
	page := `{"name":"page_view","url":"https://shop.example/"}`

	cases := []struct {
		name   string
		body   string
		option func(*http.Request)
		want   int
	}{
		{"unknown site", `{"site":"pk_nope","events":[` + page + `]}`, nil, http.StatusNotFound},
		{"another shop's origin", `{"site":"pk_shop","events":[` + page + `]}`, header("Origin", "https://evil.example"), http.StatusForbidden},
		{"broken json", `{"site":`, nil, http.StatusBadRequest},
		{"no events", `{"site":"pk_shop","events":[]}`, nil, http.StatusBadRequest},
		{"oversized", `{"site":"pk_shop","pad":"` + strings.Repeat("x", maxBeaconBytes) + `"}`, nil, http.StatusRequestEntityTooLarge},
		{"own subdomain", `{"site":"pk_shop","events":[` + page + `]}`, header("Origin", "https://m.shop.example"), http.StatusNoContent},
		{"a lookalike origin", `{"site":"pk_shop","events":[` + page + `]}`, header("Origin", "https://evil.example/.shop.example"), http.StatusForbidden},
		{"own origin with a port", `{"site":"pk_shop","events":[` + page + `]}`, header("Origin", "https://shop.example:8443"), http.StatusNoContent},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var options []func(*http.Request)
			if c.option != nil {
				options = append(options, c.option)
			}
			expectStatus(t, shop.post("/e", c.body, options...), c.want)
		})
	}
}

func TestInvalidEventsAreDroppedAndTheRestKept(t *testing.T) {
	shop := newShop(t)
	w := shop.post("/e", `{"site":"pk_shop","events":[{"name":"Add To Cart"},{"name":"page_view","url":"https://shop.example/"}]}`)

	expectStatus(t, w, http.StatusNoContent)
	if got := len(shop.sink.all()); got != 1 {
		t.Fatalf("stored %d events, want 1", got)
	}
	if shop.server.Stats().Dropped(dropInvalid) != 1 {
		t.Error("the invalid event was not counted")
	}
}

func TestBotsAreFilteredSilently(t *testing.T) {
	shop := newShop(t)
	page := `{"site":"pk_shop","events":[{"name":"page_view","url":"https://shop.example/"}]}`

	for _, ua := range []string{
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/131.0.0.0 Safari/537.36",
		"curl/8.7.1",
		"",
	} {
		expectStatus(t, shop.post("/e", page, header("User-Agent", ua)), http.StatusNoContent)
	}

	if got := len(shop.sink.all()); got != 0 {
		t.Fatalf("%d bot events were stored", got)
	}
	if shop.server.Stats().Dropped(dropBot) != 4 {
		t.Errorf("dropped bots = %d, want 4", shop.server.Stats().Dropped(dropBot))
	}
}

func TestAIAssistantsAreKeptAsAgents(t *testing.T) {
	shop := newShop(t)
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"page_view","url":"https://shop.example/"}]}`,
		header("Signature-Agent", `"https://chatgpt.com"`))

	if e := shop.sink.last(t); e.Surface != events.Agent {
		t.Fatalf("surface = %v, want agent", e.Surface)
	}
}

func TestRetriedEventsWithAnIDAreStoredOnce(t *testing.T) {
	shop := newShop(t)
	body := `{"site":"pk_shop","events":[{"id":"evt-1","name":"page_view","url":"https://shop.example/"}]}`
	shop.post("/e", body)
	shop.post("/e", body)

	if got := len(shop.sink.all()); got != 1 {
		t.Fatalf("stored %d copies, want 1", got)
	}
}

func TestAFullBufferRefusesInsteadOfBlocking(t *testing.T) {
	shop := newShop(t)
	shop.sink.full = true

	w := shop.post("/e/orb?site=pk_shop", `[{"id":"a","type":"product.viewed","time":"2026-12-11T10:00:00Z","data":{"reference":"A","title":"A","price":{"amount":100,"currency":"EUR"}}}]`)

	expectStatus(t, w, http.StatusServiceUnavailable)
	if shop.server.Stats().Dropped(dropOverflow) != 1 {
		t.Error("the overflow was not counted")
	}
}

func TestTheTrackerScriptIsServedCompressedAndCached(t *testing.T) {
	shop := newShop(t, func(o *Options) { o.Script = []byte("(function(){/* spur */})();") })

	r := httptestRequest(http.MethodGet, "/s.js", header("Accept-Encoding", "gzip, br"))
	w := serve(shop, r)
	expectStatus(t, w, http.StatusOK)
	if w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("ETag") == "" || !strings.Contains(w.Header().Get("Cache-Control"), "max-age") {
		t.Fatalf("headers = %v", w.Header())
	}

	again := serve(shop, httptestRequest(http.MethodGet, "/s.js", header("If-None-Match", w.Header().Get("ETag"))))
	expectStatus(t, again, http.StatusNotModified)
}
