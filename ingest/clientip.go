package ingest

import (
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// TrustedProxies decides whose X-Forwarded-For is believed. Only a hop that
// is itself a trusted proxy may report the address before it; anything a
// client writes into the header is ignored.
type TrustedProxies []netip.Prefix

func ParseTrustedProxies(spec string) (TrustedProxies, error) {
	var proxies TrustedProxies
	for entry := range strings.SplitSeq(spec, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if !strings.Contains(entry, "/") {
			addr, err := netip.ParseAddr(entry)
			if err != nil {
				return nil, fmt.Errorf("ingest: trusted proxy %q: %w", entry, err)
			}
			entry = netip.PrefixFrom(addr, addr.BitLen()).String()
		}
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			return nil, fmt.Errorf("ingest: trusted proxy %q: %w", entry, err)
		}
		proxies = append(proxies, prefix.Masked())
	}

	return proxies, nil
}

func (t TrustedProxies) trusts(addr netip.Addr) bool {
	for _, prefix := range t {
		if prefix.Contains(addr) {
			return true
		}
	}

	return false
}

// ClientIP walks X-Forwarded-For from the right, past trusted proxies, to
// the first address a trusted hop vouches for.
func (t TrustedProxies) ClientIP(r *http.Request) netip.Addr {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	addr := remote.Addr().Unmap()
	if !t.trusts(addr) {
		return addr
	}

	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for _, hop := range slices.Backward(hops) {
		hop, err := netip.ParseAddr(strings.TrimSpace(hop))
		if err != nil {
			return addr
		}
		addr = hop.Unmap()
		if !t.trusts(addr) {
			return addr
		}
	}

	return addr
}
