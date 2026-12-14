package ingest

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"app/pkg/events"
)

var edgeSecret = []byte("edge-secret")

// signed returns request options that add the edge headers the Cloudflare
// Worker sends, signed at the given moment.
func signed(at time.Time, ip, geo, asn, client string) func(*http.Request) {
	ts := strconv.FormatInt(at.Unix(), 10)

	return func(r *http.Request) {
		r.Header.Set(headerIP, ip)
		r.Header.Set(headerGeo, geo)
		r.Header.Set(headerASN, asn)
		r.Header.Set(headerClient, client)
		r.Header.Set(headerTime, ts)
		r.Header.Set(headerSig, SignEdge(edgeSecret, ts, ip, geo, asn, client))
	}
}

func TestShoppersOnHostingNetworksCount(t *testing.T) {
	shop := newShop(t, withEdge(true))

	// A VPN exit at Hetzner with a human bot score is a shopper.
	shop.post("/e", edgePage, signed(testNow, "203.0.113.10", "country=DE", "asn=24940", "score=90"))
	if n := len(shop.sink.all()); n != 1 {
		t.Fatalf("stored %d events from a hosting network, want 1", n)
	}
}

func TestOperatorsCanBlockNetworks(t *testing.T) {
	shop := newShop(t, withEdge(true), func(o *Options) { o.BlockedASNs = []uint32{24940} })

	shop.post("/e", edgePage, signed(testNow, "203.0.113.10", "country=DE", "asn=24940", "score=90"))
	if n := len(shop.sink.all()); n != 0 {
		t.Fatalf("stored %d events from a blocked network", n)
	}
}

func withEdge(required bool) func(*Options) {
	return func(o *Options) {
		o.Edge = NewEdge(edgeSecret, time.Minute)
		o.RequireEdge = required
	}
}

const edgePage = `{"site":"pk_shop","events":[{"name":"page_view","url":"https://shop.example/"}]}`

func TestSignedEdgeHeadersCarryTheVisitorsLocation(t *testing.T) {
	shop := newShop(t, withEdge(true))
	geo := "country=DE&region=Bavaria&city=Munich&postal=80331"

	expectStatus(t, shop.post("/e", edgePage, from("10.0.0.1"),
		signed(testNow, "203.0.113.7", geo, "asn=3320&org=Deutsche+Telekom+AG", "rtt=23&score=88")), http.StatusNoContent)
	first := shop.sink.last(t)

	if first.Country != "DE" || first.Region != "Bavaria" || first.City != "Munich" || first.ASN != 3320 || first.ASOrg != "Deutsche Telekom AG" || first.RTTMillis != 23 {
		t.Fatalf("edge context: %q %q %q %d %q rtt=%d", first.Country, first.Region, first.City, first.ASN, first.ASOrg, first.RTTMillis)
	}

	// The session follows the signed visitor IP, not the Worker's socket.
	shop.post("/e", edgePage, from("10.0.0.2"), signed(testNow, "203.0.113.7", geo, "asn=3320", "rtt=40"))
	if shop.sink.last(t).SessionID != first.SessionID {
		t.Fatal("the session id followed the proxy address")
	}
}

func TestForgedOrStaleEdgeHeadersAreRefused(t *testing.T) {
	shop := newShop(t, withEdge(false))

	tampered := func(r *http.Request) {
		signed(testNow, "203.0.113.7", "country=DE", "asn=3320", "")(r)
		r.Header.Set(headerGeo, "country=US")
	}
	expectStatus(t, shop.post("/e", edgePage, tampered), http.StatusForbidden)
	expectStatus(t, shop.post("/e", edgePage, signed(testNow.Add(-2*time.Minute), "203.0.113.7", "country=DE", "", "")), http.StatusForbidden)
	expectStatus(t, shop.post("/e", edgePage, signed(testNow, "not-an-ip", "", "", "")), http.StatusForbidden)

	if n := len(shop.sink.all()); n != 0 {
		t.Fatalf("stored %d events from forged headers", n)
	}
	if shop.server.Stats().Dropped(dropEdge) != 3 {
		t.Error("forged requests were not counted")
	}

	// Without RequireEdge an unsigned request still counts, from its socket.
	expectStatus(t, shop.post("/e", edgePage), http.StatusNoContent)
}

func TestRequiredEdgeRefusesDirectRequests(t *testing.T) {
	shop := newShop(t, withEdge(true))
	expectStatus(t, shop.post("/e", edgePage), http.StatusForbidden)
}

func TestTheEdgeBotVerdictDecides(t *testing.T) {
	shop := newShop(t, withEdge(true))

	shop.post("/e", edgePage, signed(testNow, "203.0.113.8", "country=US", "asn=7922", "score=12"))
	shop.post("/e", edgePage, signed(testNow, "203.0.113.9", "country=US", "asn=7922", "score=95&verified=1&category=Search+Engine+Crawler"))
	if n := len(shop.sink.all()); n != 0 {
		t.Fatalf("stored %d automated events", n)
	}

	shop.post("/e", edgePage, signed(testNow, "203.0.113.11", "country=US", "asn=7922", "score=1&verified=1&category=AI+Assistant"))
	shop.post("/e", edgePage, signed(testNow, "203.0.113.12", "country=US", "asn=7922", "score=5&signed=1"))
	for _, e := range shop.sink.all() {
		if e.Surface != events.Agent {
			t.Errorf("an assistant acting for a shopper must count as an agent, got %v", e.Surface)
		}
	}
	if n := len(shop.sink.all()); n != 2 {
		t.Fatalf("kept %d agent events, want 2", n)
	}
}
