// Package ingest is the hot path that collects browser events. It never
// imports go.laravel.com, never touches a database or the network while a
// request is open, and answers 204 as soon as events are queued.
package ingest

import (
	"cmp"
	"net/http"
	"time"

	"app/ingest/geo"
	"app/pkg/brand"
	"app/pkg/events"
)

// Sink takes ownership of a batch of normalized events. Push must not
// block; it reports false when the batch could not be queued.
type Sink interface {
	Push(batch []events.Event) bool
}

type Options struct {
	Sites    *Sites
	Sink     Sink
	Identity *Identity
	Geo      *geo.DB // nil skips lookups
	Edge     *Edge   // nil accepts unsigned requests only
	// RequireEdge refuses requests that did not come through the edge.
	RequireEdge bool
	Proxies     TrustedProxies
	Rate        Rate
	// BotScoreFloor drops edge-scored requests below it; 0 means BotScoreFloor.
	BotScoreFloor int
	BlockedASNs   []uint32

	SessionCache   int
	UserAgentCache int
	DedupCache     int

	// Script is the built tracker served at /s.js.
	Script []byte
	// Metrics adds counters from other parts of the binary to /metrics.
	Metrics []MetricsWriter

	Now func() time.Time
}

// Server is the collector: its options plus the state it derives from them.
type Server struct {
	opts Options

	blocked  map[uint32]bool
	agents   *UserAgents
	sessions *Sessions
	seen     *Cache[uint64, struct{}]
	tracker  *script
	stats    *Stats
}

func New(opts Options) *Server {
	opts.BotScoreFloor = cmp.Or(opts.BotScoreFloor, BotScoreFloor)
	if opts.Now == nil {
		opts.Now = time.Now
	}

	s := &Server{
		opts:     opts,
		blocked:  map[uint32]bool{},
		agents:   NewUserAgents(cmp.Or(opts.UserAgentCache, 20_000)),
		sessions: NewSessions(cmp.Or(opts.SessionCache, 250_000)),
		seen:     NewCache[uint64, struct{}](cmp.Or(opts.DedupCache, 200_000)),
		tracker:  newScript(opts.Script),
		stats:    NewStats(),
	}
	for _, asn := range opts.BlockedASNs {
		s.blocked[asn] = true
	}

	return s
}

func (s *Server) Stats() *Stats {
	return s.stats
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /e", s.timed(s.collect))
	mux.HandleFunc("POST /e/orb", s.timed(s.collectOrb))
	mux.HandleFunc("OPTIONS /e/orb", s.preflightOrb)
	mux.HandleFunc("GET "+brand.ScriptPath, s.tracker.serve)
	mux.HandleFunc("GET /metrics", s.serveMetrics)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	return mux
}

func (s *Server) timed(handle http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		handle(w, r)
		s.stats.observe(time.Since(start))
	}
}
