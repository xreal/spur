package uptime_test

import (
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"app/uptime"
)

var loopback = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}

// local probes only the test's own server on 127.0.0.1; every other private
// address stays as closed as in production.
func local() *uptime.Prober {
	return uptime.NewProber(uptime.Options{Allow: loopback})
}

func get(url string) uptime.Target {
	return uptime.Target{URL: url, Method: http.MethodGet, Timeout: 2 * time.Second}
}

func serve(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return server
}

func TestAProbeNeverReachesThePrivateNetwork(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	probe := uptime.NewProber(uptime.Options{}).Probe(t.Context(), get(server.URL))

	if probe.OK || probe.Failure != uptime.Blocked {
		t.Fatalf("probed %s: %+v", server.URL, probe)
	}
	if strings.Contains(probe.Detail, "127.0.0.1") {
		t.Errorf("detail names the address: %q", probe.Detail)
	}
}

func TestARedirectIsGuardedLikeTheFirstRequest(t *testing.T) {
	for _, target := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://127.0.0.2:80/admin",
		"http://[::1]:8080/",
	} {
		server := serve(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target, http.StatusFound)
		})

		probe := local().Probe(t.Context(), get(server.URL))

		if probe.OK || probe.Failure != uptime.Blocked {
			t.Errorf("followed a redirect to %s: %+v", target, probe)
		}
	}
}

func TestAPageSettlesWithinThreeRedirects(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		hops := len(r.URL.Query().Get("hop"))
		if hops == 3 {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.Redirect(w, r, "/?hop="+strings.Repeat("x", hops+1), http.StatusFound)
	})
	endless := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/", http.StatusFound)
	})

	if probe := local().Probe(t.Context(), get(server.URL)); !probe.OK || probe.StatusCode != http.StatusOK {
		t.Errorf("three redirects: %+v", probe)
	}
	if probe := local().Probe(t.Context(), get(endless.URL)); probe.OK || probe.Failure != uptime.Network {
		t.Errorf("endless redirects: %+v", probe)
	}
}

func TestAnExpectedRedirectIsAnAnswer(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://shop.example/", http.StatusMovedPermanently)
	})
	target := get(server.URL)
	target.ExpectedStatus = http.StatusMovedPermanently

	if probe := local().Probe(t.Context(), target); !probe.OK || probe.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("probe: %+v", probe)
	}
}

func TestAPageMustAnswerWithTheExpectedStatus(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	if probe := local().Probe(t.Context(), get(server.URL)); !probe.OK || probe.Total <= 0 {
		t.Errorf("any 2xx: %+v", probe)
	}
	exact := get(server.URL)
	exact.ExpectedStatus = http.StatusOK
	if probe := local().Probe(t.Context(), exact); probe.OK || probe.Failure != uptime.Status || probe.StatusCode != http.StatusNoContent {
		t.Errorf("exact 200: %+v", probe)
	}
	if probe := local().Probe(t.Context(), get(server.URL+"/broken")); probe.Failure != uptime.Status || probe.Detail != "The page answered 500." {
		t.Errorf("500: %+v", probe)
	}
}

func TestAKeywordMustAppearInTheFirstSixtyFourKilobytes(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/late" {
			_, _ = w.Write([]byte(strings.Repeat(" ", 64<<10)))
		}
		_, _ = w.Write([]byte("<h1>Clay &amp; Crema</h1><a href=/checkout>Checkout</a>"))
	})
	target := func(path, keyword string) uptime.Target {
		target := get(server.URL + path)
		target.Keyword = keyword
		return target
	}

	if probe := local().Probe(t.Context(), target("/", "Checkout")); !probe.OK {
		t.Errorf("keyword on the page: %+v", probe)
	}
	if probe := local().Probe(t.Context(), target("/", "Database error")); probe.OK || probe.Failure != uptime.Keyword {
		t.Errorf("keyword missing: %+v", probe)
	}
	if probe := local().Probe(t.Context(), target("/late", "Checkout")); probe.OK || probe.Failure != uptime.Keyword {
		t.Errorf("keyword after 64 KB: %+v", probe)
	}
}

func TestASlowPageTimesOut(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	})
	target := get(server.URL)
	target.Timeout = 100 * time.Millisecond

	if probe := local().Probe(t.Context(), target); probe.OK || probe.Failure != uptime.Timeout {
		t.Fatalf("probe: %+v", probe)
	}
}

func TestAProbeReadsWhenTheCertificateExpires(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())

	trusting := uptime.NewProber(uptime.Options{Allow: loopback, RootCAs: roots})
	probe := trusting.Probe(t.Context(), get(server.URL))
	if !probe.OK || !probe.CertificateExpires.Equal(server.Certificate().NotAfter) || probe.TLS <= 0 {
		t.Errorf("trusted: %+v, want expiry %s", probe, server.Certificate().NotAfter)
	}

	if probe := local().Probe(t.Context(), get(server.URL)); probe.OK || probe.Failure != uptime.TLS {
		t.Errorf("untrusted: %+v", probe)
	}
}

func TestAFailureCountsOnlyOnceConfirmed(t *testing.T) {
	var requests atomic.Int32
	flaky := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
		}
	})
	down := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	prober := uptime.NewProber(uptime.Options{Allow: loopback, ConfirmAfter: 10 * time.Millisecond})

	probes := prober.Verify(t.Context(), get(flaky.URL))
	if len(probes) != 2 || probes[0].OK || !probes[1].OK {
		t.Errorf("a blip: %+v", probes)
	}
	if !probes[1].At.After(probes[0].At.Add(10 * time.Millisecond)) {
		t.Errorf("confirmed without waiting: %s then %s", probes[0].At, probes[1].At)
	}

	probes = prober.Verify(t.Context(), get(down.URL))
	if len(probes) != 2 || probes[0].OK || probes[1].OK || probes[1].StatusCode != http.StatusServiceUnavailable {
		t.Errorf("an outage: %+v", probes)
	}

	requests.Store(1)
	if probes := prober.Verify(t.Context(), get(flaky.URL)); len(probes) != 1 || !probes[0].OK {
		t.Errorf("a healthy page: %+v", probes)
	}
}
