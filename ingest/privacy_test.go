package ingest

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/ClickHouse/ch-go/proto"

	"app/pkg/events"
)

// The visitor's IP may resolve a location and key a session hash, and then
// it must be gone: not in any stored column, not in any log line.
func TestRawIPsNeverReachStorageOrLogs(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	const ip = "203.0.113.77"
	shop := newShop(t)
	shop.post("/e", `{"site":"pk_shop","consent":true,"events":[
		{"name":"page_view","url":"https://shop.example/?utm_source=x","referrer":"https://203.0.113.77/"},
		{"name":"search","url":"https://shop.example/search","query":"call me 0170 1234567 or a@b.de"}]}`, from(ip))

	stored := shop.sink.all()
	if len(stored) != 2 {
		t.Fatalf("stored %d events", len(stored))
	}

	batch := events.NewColumns()
	for i := range stored {
		batch.Append(&stored[i])
	}
	var block proto.Buffer
	if err := batch.EncodeNative(&block); err != nil {
		t.Fatal(err)
	}

	addr := netip.MustParseAddr(ip)
	as4, as16 := addr.As4(), addr.As16()
	for name, needle := range map[string][]byte{"text": []byte(ip), "4 bytes": as4[:], "16 bytes": as16[:]} {
		if bytes.Contains(block.Buf, needle) {
			t.Errorf("the stored rows contain the IP as %s", name)
		}
		if bytes.Contains(logs.Bytes(), needle) {
			t.Errorf("the logs contain the IP as %s", name)
		}
	}
	if q := stored[1].SearchQuery; strings.Contains(q, "1234567") || strings.Contains(q, "a@b.de") {
		t.Errorf("search query kept personal data: %q", q)
	}
}

func TestTheDailySaltRotationUnlinksSessions(t *testing.T) {
	identity := NewIdentity([]byte("secret"))
	ip := netip.MustParseAddr("198.51.100.1")

	before, _, _ := identity.Session(1, ip, chromeUA)
	again, _, _ := identity.Session(1, ip, chromeUA)
	identity.Rotate()
	after, yesterday, rotated := identity.Session(1, ip, chromeUA)

	if before != again {
		t.Fatal("one salt day must give one session id")
	}
	if after == before {
		t.Fatal("a new salt must give a new session id")
	}
	if !rotated || yesterday != before {
		t.Fatal("yesterday's id must stay computable until the next rotation")
	}

	identity.Rotate()
	_, dayBefore, _ := identity.Session(1, ip, chromeUA)
	if dayBefore == before {
		t.Fatal("a salt two rotations old must be gone")
	}
}

func TestSessionsAreScopedToTheirSite(t *testing.T) {
	identity := NewIdentity(nil)
	ip := netip.MustParseAddr("198.51.100.1")

	a, _, _ := identity.Session(1, ip, chromeUA)
	b, _, _ := identity.Session(2, ip, chromeUA)
	if a == b {
		t.Fatal("two shops can link a shopper through the session id")
	}
}

func TestASessionLiveAtMidnightKeepsItsID(t *testing.T) {
	shop := newShop(t)
	page := `{"site":"pk_shop","events":[{"name":"page_view","url":"https://shop.example/"}]}`

	shop.post("/e", page)
	before := shop.sink.last(t).SessionID
	shop.server.opts.Identity.Rotate()
	shop.post("/e", page)

	if after := shop.sink.last(t).SessionID; after != before {
		t.Fatal("a session open across the salt rotation was split in two")
	}

	shop.post("/e", page, from("192.0.2.200"))
	if fresh := shop.sink.last(t).SessionID; fresh == before {
		t.Fatal("a new visitor after midnight must not inherit an old session")
	}
}

func TestAnIdleSessionIsNotContinuedAfterMidnight(t *testing.T) {
	shop := newShop(t)
	page := `{"site":"pk_shop","events":[{"name":"page_view","url":"https://shop.example/"}]}`

	shop.post("/e", page)
	before := shop.sink.last(t).SessionID
	shop.server.opts.Identity.Rotate()
	shop.server.opts.Now = func() time.Time { return testNow.Add(sessionIdle) }
	shop.post("/e", page)

	if after := shop.sink.last(t).SessionID; after == before {
		t.Fatal("yesterday's salt linked two visits half an hour apart")
	}
}

func TestSipHashMatchesTheReferenceVector(t *testing.T) {
	// SipHash-2-4 paper, appendix A: key 00..0f, message 00..0e.
	var msg [15]byte
	for i := range msg {
		msg[i] = byte(i)
	}

	if got := sipHash(0x0706050403020100, 0x0f0e0d0c0b0a0908, msg[:]); got != 0xa129ca6149be45e5 {
		t.Fatalf("sipHash = %#x", got)
	}
}

func TestSearchIsMaskedBeforeItIsQueued(t *testing.T) {
	shop := newShop(t)
	expectStatus(t, shop.post("/e", `{"site":"pk_shop","events":[{"name":"search","query":"Rote Schuhe","results":0}]}`), http.StatusNoContent)

	if e := shop.sink.last(t); e.SearchQuery != "rote schuhe" || e.SearchResults != 0 {
		t.Fatalf("query = %q results = %d", e.SearchQuery, e.SearchResults)
	}
}
