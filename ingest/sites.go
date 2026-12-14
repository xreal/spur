package ingest

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"app/pkg/events"
)

type Site struct {
	ID       uint32
	Key      string // the public key in the script tag
	Domain   string
	Consent  ConsentMode
	Currency string

	// Environment is the shop environment whose events count: "live" unless
	// the site tracks a test shop, such as OrbCart's "test".
	Environment string

	// Limits outlive registry refreshes: a reload must not hand a flooding
	// site a fresh bucket.
	limits *siteLimits
}

type siteLimits struct {
	rate   limiter
	names  nameSet
	values propValues
}

// AllowsOrigin reports whether a browser Origin belongs to the shop. Beacons
// without an Origin header (server-side senders) are allowed.
func (s *Site) AllowsOrigin(origin string) bool {
	if origin == "" || s.Domain == "" {
		return true
	}

	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())

	return host == s.Domain || strings.HasSuffix(host, "."+s.Domain)
}

// SiteSource loads every site; the registry calls it off the hot path.
type SiteSource func(ctx context.Context) ([]Site, error)

// Sites is an in-memory registry refreshed in the background. Lookups read
// an immutable snapshot through one atomic load and never touch a database.
type Sites struct {
	byKey  atomic.Pointer[map[string]*Site]
	source SiteSource
}

func NewSites(source SiteSource) *Sites {
	s := &Sites{source: source}
	s.byKey.Store(&map[string]*Site{})

	return s
}

func (s *Sites) ByKey(key string) (*Site, bool) {
	site, ok := (*s.byKey.Load())[key]
	return site, ok
}

func (s *Sites) Len() int {
	return len(*s.byKey.Load())
}

// Refresh replaces the snapshot. On failure the previous snapshot stays, so
// a database hiccup never stops ingestion.
func (s *Sites) Refresh(ctx context.Context) error {
	loaded, err := s.source(ctx)
	if err != nil {
		return err
	}

	previous := map[uint32]*siteLimits{}
	for _, site := range *s.byKey.Load() {
		previous[site.ID] = site.limits
	}

	next := make(map[string]*Site, len(loaded))
	for _, site := range loaded {
		site.Domain = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(site.Domain)), "www.")
		site.Currency = strings.ToUpper(site.Currency)
		site.limits = previous[site.ID]
		if site.limits == nil {
			site.limits = &siteLimits{}
		}
		next[site.Key] = &site
	}
	s.byKey.Store(&next)

	return nil
}

// Run refreshes every interval until ctx ends.
func (s *Sites) Run(ctx context.Context, every time.Duration) {
	// NewTicker, not time.Tick: it panics on a non-positive interval
	// instead of returning a channel that never fires.
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.Refresh(ctx); err != nil {
				slog.Warn("site registry refresh failed; keeping the last snapshot", "err", err, "sites", s.Len())
			}
		}
	}
}

// StaticSites parses "id:key:domain[:consent[:currency[:environment]]]" entries separated
// by commas, for benchmarks and database-free development runs.
func StaticSites(spec string) (SiteSource, error) {
	var sites []Site
	for entry := range strings.SplitSeq(spec, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		parts := strings.Split(entry, ":")
		if len(parts) < 3 {
			return nil, fmt.Errorf("ingest: static site %q needs id:key:domain", entry)
		}
		id, err := strconv.ParseUint(parts[0], 10, 32)
		if err != nil {
			return nil, fmt.Errorf("ingest: static site %q: %w", entry, err)
		}

		site := Site{ID: uint32(id), Key: parts[1], Domain: parts[2], Consent: ConsentRequired, Currency: "EUR", Environment: "live"}
		if len(parts) > 3 {
			site.Consent = ConsentMode(parts[3])
		}
		if len(parts) > 4 {
			site.Currency = parts[4]
		}
		if len(parts) > 5 {
			site.Environment = parts[5]
		}
		sites = append(sites, site)
	}

	return func(context.Context) ([]Site, error) { return sites, nil }, nil
}

// MaxCustomNames caps the distinct non-built-in event names a site may
// introduce, so a buggy merchant script cannot blow up the LowCardinality
// dictionaries of a shared events table.
const MaxCustomNames = 100

// Rate is a per-site token bucket: Events per second, Burst at once.
type Rate struct {
	Events float64
	Burst  int
}

// limiter is a lock-free GCRA (generic cell rate algorithm) bucket: one
// atomic "theoretical arrival time" per site replaces a mutex-guarded token
// count, so concurrent requests for one busy site never queue on a lock.
type limiter struct {
	tat atomic.Int64 // unix nanos
}

func (l *limiter) allow(now time.Time, n int, rate Rate) bool {
	if rate.Events <= 0 {
		return true
	}

	interval := int64(float64(time.Second) / rate.Events)
	window := interval * int64(max(rate.Burst, 1))
	at := now.UnixNano()

	for {
		tat := l.tat.Load()
		next := max(tat, at) + interval*int64(n)
		if next-at > window {
			return false
		}
		if l.tat.CompareAndSwap(tat, next) {
			return true
		}
	}
}

// nameSet remembers a site's custom event names. Reads are lock-free on an
// immutable snapshot; the mutex only serializes the rare first sighting of
// a new name.
type nameSet struct {
	names atomic.Pointer[map[events.Name]struct{}]
	mu    sync.Mutex
}

func (s *nameSet) admit(name events.Name) bool {
	if name.Builtin() {
		return true
	}
	if known := s.names.Load(); known != nil {
		if _, ok := (*known)[name]; ok {
			return true
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	known := s.names.Load()
	if known == nil {
		known = &map[events.Name]struct{}{}
	}
	if _, ok := (*known)[name]; ok {
		return true
	}
	if len(*known) >= MaxCustomNames {
		return false
	}

	grown := make(map[events.Name]struct{}, len(*known)+1)
	for existing := range *known {
		grown[existing] = struct{}{}
	}
	grown[name] = struct{}{}
	s.names.Store(&grown)

	return true
}
