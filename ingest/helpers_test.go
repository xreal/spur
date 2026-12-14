package ingest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"app/pkg/events"
)

// recorder is a Sink that keeps what it receives.
type recorder struct {
	mu     sync.Mutex
	events []events.Event
	full   bool
}

func (r *recorder) Push(batch []events.Event) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.full {
		return false
	}
	r.events = append(r.events, batch...)

	return true
}

func (r *recorder) all() []events.Event {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]events.Event(nil), r.events...)
}

func (r *recorder) last(t *testing.T) events.Event {
	t.Helper()
	all := r.all()
	if len(all) == 0 {
		t.Fatal("no event reached the sink")
	}

	return all[len(all)-1]
}

var testNow = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

// shop is a running ingest server for one or more static test sites.
type shop struct {
	t      *testing.T
	server *Server
	sink   *recorder
}

func newShop(t *testing.T, configure ...func(*Options)) *shop {
	t.Helper()

	source, err := StaticSites("1:pk_shop:shop.example:consent,2:pk_full:full.example:full,3:pk_anon:anon.example:cookieless")
	if err != nil {
		t.Fatal(err)
	}
	sites := NewSites(source)
	if err := sites.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}

	sink := &recorder{}
	opts := Options{
		Sites:    sites,
		Sink:     sink,
		Identity: NewIdentity([]byte("test-secret")),
		Rate:     Rate{Events: 1000, Burst: 1000},
		Now:      func() time.Time { return testNow },
	}
	for _, apply := range configure {
		apply(&opts)
	}

	return &shop{t: t, server: New(opts), sink: sink}
}

const chromeUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// post sends body to path from a desktop Chrome at remote, letting each
// request option adjust headers.
func (s *shop) post(path, body string, options ...func(*http.Request)) *httptest.ResponseRecorder {
	s.t.Helper()

	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.RemoteAddr = "198.51.100.23:51234"
	r.Header.Set("Content-Type", "text/plain;charset=UTF-8")
	r.Header.Set("User-Agent", chromeUA)
	r.Header.Set("Accept-Language", "de-DE,de;q=0.9,en;q=0.8")
	for _, option := range options {
		option(r)
	}

	w := httptest.NewRecorder()
	s.server.Handler().ServeHTTP(w, r)

	return w
}

func from(ip string) func(*http.Request) {
	return func(r *http.Request) { r.RemoteAddr = ip + ":40000" }
}

func header(key, value string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set(key, value) }
}

func withCookie(c *http.Cookie) func(*http.Request) {
	return func(r *http.Request) { r.AddCookie(c) }
}

func expectStatus(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("status = %d, want %d", w.Code, want)
	}
}

func httptestRequest(method, path string, options ...func(*http.Request)) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	for _, option := range options {
		option(r)
	}

	return r
}

func serve(s *shop, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.server.Handler().ServeHTTP(w, r)

	return w
}
