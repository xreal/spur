package ingest

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPTrustsOnlyConfiguredProxies(t *testing.T) {
	proxies, err := ParseTrustedProxies("10.0.0.0/8, 127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct{ remote, xff, want string }{
		{"203.0.113.5:1", "6.6.6.6", "203.0.113.5"},                       // a client cannot claim an address
		{"10.1.2.3:1", "198.51.100.7", "198.51.100.7"},                    // a trusted proxy can
		{"10.1.2.3:1", "6.6.6.6, 198.51.100.7, 10.9.9.9", "198.51.100.7"}, // only the hops it vouches for
		{"127.0.0.1:1", "", "127.0.0.1"},
		{"[::ffff:10.1.2.3]:1", "2001:db8::1", "2001:db8::1"},
	} {
		r := httptest.NewRequest("POST", "/e", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := proxies.ClientIP(r).String(); got != c.want {
			t.Errorf("remote %s xff %q: got %s, want %s", c.remote, c.xff, got, c.want)
		}
	}
}
