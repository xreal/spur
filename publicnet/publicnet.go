// Package publicnet keeps outbound requests to addresses members typed in
// (monitored pages, alert webhooks) on the public internet, so they can never
// reach this server's own network or a cloud's metadata service.
package publicnet

import (
	"errors"
	"net/netip"
	"strings"
	"syscall"
)

// ErrBlocked marks a connection to an address that is not public. Its
// message names no address: it ends up in incidents and delivery errors.
var ErrBlocked = errors.New("the host resolves to an address that is not on the public internet")

// reserved are the ranges netip has no predicate for that still never lead
// to a public web server: shared carrier NAT (and Alibaba's metadata at
// 100.100.100.200), IETF protocol assignments, benchmarking, the old class
// E, NAT64, 6to4 and Teredo (which wrap any IPv4 address, private ones
// too), IPv6 discard and documentation, and the deprecated site-local
// block.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("fec0::/10"),
}

// IsPublic reports whether addr may be reached: no loopback,
// private, link-local (cloud metadata at 169.254.169.254 among them),
// multicast or otherwise reserved address, also when it hides in IPv6.
func IsPublic(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	for _, prefix := range reserved {
		if prefix.Contains(addr) {
			return false
		}
	}

	return true
}

// IsPublicHost reports whether the host of a URL someone typed in may lead
// to the public internet: no private or reserved address and no name only
// this machine or network knows. A public name that resolves privately is
// refused later by Control.
func IsPublicHost(host string) bool {
	host = strings.ToLower(host)
	if addr, err := netip.ParseAddr(host); err == nil {
		return IsPublic(addr)
	}

	return host != "localhost" && !strings.HasSuffix(host, ".localhost") &&
		!strings.HasSuffix(host, ".internal") && !strings.HasSuffix(host, ".local")
}

// Control runs after DNS and before every connection of a net.Dialer, so a
// name that resolves privately, or a redirect to one, is refused at the
// socket. allowed lets tests reach their own loopback servers.
func Control(allowed []netip.Prefix) func(network, address string, _ syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		target, err := netip.ParseAddrPort(address)
		if err != nil {
			return ErrBlocked
		}
		addr := target.Addr().Unmap()
		for _, prefix := range allowed {
			if prefix.Contains(addr) {
				return nil
			}
		}
		if !IsPublic(addr) {
			return ErrBlocked
		}

		return nil
	}
}
