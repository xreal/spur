package ingest

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"sync"
	"time"

	"app/ingest/geo"
	"app/pkg/brand"
)

// The edge proxy (edge/cloudflare) forwards what Cloudflare knows about a
// visitor in these headers and signs all of them together:
//
//	X-Spur-Ip      203.0.113.7
//	X-Spur-Geo     country=DE&region=Bavaria&city=Munich
//	X-Spur-Asn     asn=3320&org=Deutsche+Telekom+AG
//	X-Spur-Client  rtt=22&score=87&verified=0&category=&signed=0
//	X-Spur-Ts      1765400000
//	X-Spur-Sig     hex(HMAC-SHA256(secret, "v1\n" ts "\n" ip "\n" geo "\n" asn "\n" client))
//
// The Worker must forward the IP itself: Cloudflare strips CF-IPCountry and
// does not promise the visitor's CF-Connecting-IP to non-Cloudflare origins.
// score, verified and category exist only with Bot Management; signed is
// Web Bot Auth's signedAgent. Coordinates, postal and metro codes and TLS
// fingerprints are never forwarded.
var (
	headerIP     = brand.HeaderPrefix + "Ip"
	headerGeo    = brand.HeaderPrefix + "Geo"
	headerASN    = brand.HeaderPrefix + "Asn"
	headerClient = brand.HeaderPrefix + "Client"
	headerTime   = brand.HeaderPrefix + "Ts"
	headerSig    = brand.HeaderPrefix + "Sig"
)

var (
	ErrUnsignedEdge   = errors.New("ingest: request carries no edge signature")
	ErrEdgeSignature  = errors.New("ingest: edge signature does not match")
	ErrEdgeReplay     = errors.New("ingest: edge signature is outside the replay window")
	ErrEdgeIPMismatch = errors.New("ingest: signed edge IP is not an address")
)

// EdgeContext is the verified view of the visitor from the edge.
type EdgeContext struct {
	IP          netip.Addr
	Location    geo.Location
	RTTMillis   uint16
	BotScore    int // 1-99 with Bot Management, else 0
	VerifiedBot bool
	BotCategory string // Cloudflare's verified bot category, such as "AI Assistant"
	SignedAgent bool
}

type Edge struct {
	window time.Duration
	macs   sync.Pool
}

func NewEdge(secret []byte, window time.Duration) *Edge {
	return &Edge{
		window: window,
		macs:   sync.Pool{New: func() any { return hmac.New(sha256.New, secret) }},
	}
}

// Verify authenticates the edge headers. Requests without them return
// ErrUnsignedEdge so the caller can fall back to the socket address.
func (e *Edge) Verify(h http.Header, now time.Time) (EdgeContext, error) {
	sig := h.Get(headerSig)
	if sig == "" {
		return EdgeContext{}, ErrUnsignedEdge
	}

	ts, ip, geo, asn, client := h.Get(headerTime), h.Get(headerIP), h.Get(headerGeo), h.Get(headerASN), h.Get(headerClient)
	sent, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || now.Sub(time.Unix(sent, 0)).Abs() > e.window {
		return EdgeContext{}, ErrEdgeReplay
	}
	if !e.valid(sig, ts, ip, geo, asn, client) {
		return EdgeContext{}, ErrEdgeSignature
	}

	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return EdgeContext{}, ErrEdgeIPMismatch
	}

	return parseEdge(addr.Unmap(), geo, asn, client), nil
}

func (e *Edge) valid(sig, ts, ip, geo, asn, client string) bool {
	want, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}

	mac := e.macs.Get().(hash.Hash)
	defer e.macs.Put(mac)
	mac.Reset()
	writeEdgeMessage(mac, ts, ip, geo, asn, client)

	var sum [sha256.Size]byte
	return hmac.Equal(mac.Sum(sum[:0]), want)
}

// SignEdge is the reference signature the edge proxy must produce.
func SignEdge(secret []byte, ts, ip, geo, asn, client string) string {
	mac := hmac.New(sha256.New, secret)
	writeEdgeMessage(mac, ts, ip, geo, asn, client)

	return hex.EncodeToString(mac.Sum(nil))
}

func writeEdgeMessage(mac hash.Hash, ts, ip, geo, asn, client string) {
	for _, part := range [...]string{"v1", ts, ip, geo, asn, client} {
		_, _ = io.WriteString(mac, part)
		_, _ = mac.Write([]byte{'\n'})
	}
}

func parseEdge(ip netip.Addr, geoHeader, asnHeader, clientHeader string) EdgeContext {
	place, _ := url.ParseQuery(geoHeader)
	network, _ := url.ParseQuery(asnHeader)
	client, _ := url.ParseQuery(clientHeader)

	country := place.Get("country")
	if country == "XX" || len(country) != 2 {
		country = ""
	}
	number, _ := strconv.ParseUint(network.Get("asn"), 10, 32)
	rtt, _ := strconv.ParseUint(client.Get("rtt"), 10, 16)
	score, _ := strconv.Atoi(client.Get("score"))

	return EdgeContext{
		IP: ip,
		Location: geo.Location{
			Country: country,
			Region:  place.Get("region"),
			City:    place.Get("city"),
			ASN:     uint32(number),
			ASOrg:   network.Get("org"),
		},
		RTTMillis:   uint16(rtt),
		BotScore:    score,
		VerifiedBot: client.Get("verified") == "1",
		BotCategory: client.Get("category"),
		SignedAgent: client.Get("signed") == "1",
	}
}
