// Package uptime checks whether a shop's pages answer as they should. It
// reaches only the public internet, so a monitor can never be pointed at
// the server Spur runs on or the cloud around it. It runs in the app,
// never in the ingest binary.
package uptime

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"strings"
	"time"

	"app/pkg/brand"
	"app/publicnet"
)

// Failure names why a probe failed; a probe that passed has none.
type Failure string

const (
	Timeout Failure = "timeout"
	DNS     Failure = "dns"
	TLS     Failure = "tls"
	Status  Failure = "status"
	Keyword Failure = "keyword"
	Network Failure = "network"
	Blocked Failure = "blocked"
)

// A page may redirect a few times, as from http to https and on to a
// locale; any more and it would never settle. A keyword is looked for only
// in the start of the body.
const (
	maxRedirects   = 3
	bodyLimit      = 64 << 10
	defaultTimeout = 10 * time.Second
)

// Target is what to request and what counts as an answer: the expected
// status, or any 2xx when it is 0, and a keyword the body must contain.
type Target struct {
	URL            string
	Method         string
	ExpectedStatus int
	Keyword        string
	Timeout        time.Duration
}

// Probe is one request's outcome. DNS and TLS add up over redirects, TTFB
// runs until the first byte of the last answer and Total until the answer
// was read. CertificateExpires is zero for a plain-http answer.
type Probe struct {
	At                 time.Time
	OK                 bool
	StatusCode         int
	Failure            Failure
	Detail             string
	DNS                time.Duration
	TLS                time.Duration
	TTFB               time.Duration
	Total              time.Duration
	CertificateExpires time.Time
}

// Options tune a Prober. ConfirmAfter is how long Verify waits before it
// probes a failing target again. Allow and RootCAs are for tests that
// serve their own targets: extra networks the prober may reach, and the
// roots it trusts in place of the system's.
type Options struct {
	ConfirmAfter time.Duration
	Allow        []netip.Prefix
	RootCAs      *x509.CertPool
}

// Prober requests targets on the public internet only. Every probe opens
// its own connection, so each one measures DNS and TLS afresh.
type Prober struct {
	confirmAfter time.Duration
	transport    *http.Transport
}

func NewProber(options Options) *Prober {
	dialer := &net.Dialer{Timeout: defaultTimeout, Control: publicnet.Control(options.Allow)}

	return &Prober{
		confirmAfter: options.ConfirmAfter,
		transport: &http.Transport{
			Proxy:               nil,
			DialContext:         dialer.DialContext,
			DisableKeepAlives:   true,
			TLSHandshakeTimeout: defaultTimeout,
			TLSClientConfig:     &tls.Config{RootCAs: options.RootCAs},
			ForceAttemptHTTP2:   true,
		},
	}
}

// Verify probes target and, when that fails, once more after the confirm
// delay, so a single lost packet never counts as an outage. It returns
// every probe, the deciding one last.
func (p *Prober) Verify(ctx context.Context, target Target) []Probe {
	first := p.Probe(ctx, target)
	if first.OK {
		return []Probe{first}
	}

	select {
	case <-ctx.Done():
		return []Probe{first}
	case <-time.After(p.confirmAfter):
	}

	return []Probe{first, p.Probe(ctx, target)}
}

// Probe requests target once.
func (p *Prober) Probe(ctx context.Context, target Target) Probe {
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(target.Timeout, defaultTimeout))
	defer cancel()

	probe := Probe{At: time.Now()}
	var dnsStart, tlsStart time.Time
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		DNSStart:             func(httptrace.DNSStartInfo) { dnsStart = time.Now() },
		DNSDone:              func(httptrace.DNSDoneInfo) { probe.DNS += time.Since(dnsStart) },
		TLSHandshakeStart:    func() { tlsStart = time.Now() },
		TLSHandshakeDone:     func(tls.ConnectionState, error) { probe.TLS += time.Since(tlsStart) },
		GotFirstResponseByte: func() { probe.TTFB = time.Since(probe.At) },
	})

	request, err := http.NewRequestWithContext(ctx, target.Method, target.URL, nil)
	if err != nil {
		return probe.failed(Network, "The address can't be requested.")
	}
	request.Header.Set("User-Agent", brand.UptimeAgent)

	client := &http.Client{Transport: p.transport, CheckRedirect: redirects(target)}
	response, err := client.Do(request)
	if err != nil {
		probe.Total = time.Since(probe.At)
		return probe.unanswered(ctx, err)
	}
	defer response.Body.Close()

	probe.StatusCode = response.StatusCode
	if response.TLS != nil && len(response.TLS.PeerCertificates) > 0 {
		probe.CertificateExpires = response.TLS.PeerCertificates[0].NotAfter
	}

	return probe.judge(response, target)
}

func (p Probe) judge(response *http.Response, target Target) Probe {
	if !expected(response.StatusCode, target.ExpectedStatus) {
		p.Total = time.Since(p.At)
		return p.failed(Status, fmt.Sprintf("The page answered %d.", response.StatusCode))
	}
	if target.Keyword == "" {
		p.Total, p.OK = time.Since(p.At), true
		return p
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, bodyLimit))
	p.Total = time.Since(p.At)
	if err != nil {
		return p.failed(Network, "The page broke off while loading.")
	}
	if !strings.Contains(string(body), target.Keyword) {
		return p.failed(Keyword, fmt.Sprintf("The first %d KB of the page don't contain the keyword.", bodyLimit>>10))
	}
	p.OK = true

	return p
}

func expected(status, want int) bool {
	if want == 0 {
		return status >= 200 && status < 300
	}

	return status == want
}

// unanswered names why a request got no answer. The detail is written for
// the merchant and leaves out addresses and Go's error chains.
func (p Probe) unanswered(ctx context.Context, err error) Probe {
	if certificate, ok := errors.AsType[x509.CertificateInvalidError](err); ok && certificate.Cert != nil {
		p.CertificateExpires = certificate.Cert.NotAfter
	}

	switch {
	case errors.Is(err, publicnet.ErrBlocked):
		return p.failed(Blocked, "The host isn't on the public internet.")
	case errors.Is(err, errTooManyRedirects):
		return p.failed(Network, fmt.Sprintf("The page redirected more than %d times.", maxRedirects))
	case errors.Is(err, errScheme):
		return p.failed(Network, "The page redirected away from http and https.")
	case ctx.Err() != nil || isTimeout(err):
		return p.failed(Timeout, "The page didn't answer in time.")
	case isDNS(err):
		return p.failed(DNS, "The host name doesn't resolve.")
	case isTLS(err):
		return p.failed(TLS, "The certificate or the TLS handshake was refused.")
	}

	return p.failed(Network, "The connection failed.")
}

func (p Probe) failed(failure Failure, detail string) Probe {
	p.OK, p.Failure, p.Detail = false, failure, detail
	return p
}

func isTimeout(err error) bool {
	timeout, ok := errors.AsType[net.Error](err)
	return ok && timeout.Timeout()
}

func isDNS(err error) bool {
	_, ok := errors.AsType[*net.DNSError](err)
	return ok
}

// Most handshake failures are typed, but a refused protocol version still
// arrives as a plain "tls: ..." error...
func isTLS(err error) bool {
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return true
	}
	if _, ok := errors.AsType[tls.RecordHeaderError](err); ok {
		return true
	}
	if _, ok := errors.AsType[tls.AlertError](err); ok {
		return true
	}

	return strings.Contains(err.Error(), "tls: ")
}

var (
	errTooManyRedirects = errors.New("too many redirects")
	errScheme           = errors.New("redirect to another scheme")
)

// redirects follows a page to where it settles, each hop guarded again at
// the socket. A target that expects a redirect gets that answer instead.
func redirects(target Target) func(*http.Request, []*http.Request) error {
	if target.ExpectedStatus/100 == 3 {
		return func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}

	return func(request *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return errTooManyRedirects
		}
		if request.URL.Scheme != "http" && request.URL.Scheme != "https" {
			return errScheme
		}

		return nil
	}
}
