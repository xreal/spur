package publicnet_test

import (
	"net/netip"
	"testing"

	"app/publicnet"
)

func TestOnlyPublicAddressesMayBeReached(t *testing.T) {
	for address, public := range map[string]bool{
		"1.1.1.1":              true,
		"93.184.216.34":        true,
		"2606:4700::1111":      true,
		"127.0.0.1":            false,
		"10.0.0.8":             false,
		"172.20.1.1":           false,
		"192.168.1.10":         false,
		"169.254.169.254":      false,
		"100.100.100.200":      false,
		"0.0.0.0":              false,
		"224.0.0.1":            false,
		"255.255.255.255":      false,
		"::1":                  false,
		"::":                   false,
		"fe80::1":              false,
		"fd00:ec2::254":        false,
		"::ffff:127.0.0.1":     false,
		"::ffff:169.254.0.1":   false,
		"64:ff9b::7f00:1":      false,
		"2001:db8::1":          false,
		"fec0::1":              false,
		"ff02::1":              false,
		"198.18.0.1":           false,
		"240.0.0.1":            false,
		"192.0.0.170":          false,
		"203.0.113.9":          false,
		"64:ff9b:1::a9fe:a9fe": false,
		"2002:7f00:1::":        false,
		"2001:0:4136:e378::1":  false,
	} {
		if got := publicnet.IsPublic(netip.MustParseAddr(address)); got != public {
			t.Errorf("IsPublic(%s) = %v, want %v", address, got, public)
		}
	}
}
