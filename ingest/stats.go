package ingest

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync/atomic"
	"time"
)

// Drop reasons, as they appear in /metrics.
const (
	dropBot       = "bot"
	dropUnknown   = "unknown_site"
	dropOrigin    = "foreign_origin"
	dropRate      = "rate_limited"
	dropInvalid   = "invalid"
	dropCapped    = "custom_name_cap"
	dropDuplicate = "duplicate"
	dropOverflow  = "buffer_full"
	dropEdge      = "edge_signature"
	dropNotLive   = "not_live"
	dropMalformed = "malformed_batch"
	dropOversized = "oversized_batch"
)

var dropReasons = []string{
	dropBot, dropUnknown, dropOrigin, dropRate, dropInvalid, dropCapped,
	dropDuplicate, dropOverflow, dropEdge, dropNotLive, dropMalformed, dropOversized,
}

// latencyBuckets are the handler latency histogram's upper bounds.
var latencyBuckets = []time.Duration{
	25 * time.Microsecond, 50 * time.Microsecond, 100 * time.Microsecond,
	200 * time.Microsecond, 500 * time.Microsecond, time.Millisecond,
	5 * time.Millisecond, 25 * time.Millisecond,
}

// Stats are lock-free counters, exported in the Prometheus text format.
type Stats struct {
	requests atomic.Int64
	accepted atomic.Int64
	dropped  map[string]*atomic.Int64
	latency  []atomic.Int64 // one per bucket plus +Inf
	nanos    atomic.Int64
}

func NewStats() *Stats {
	s := &Stats{dropped: map[string]*atomic.Int64{}, latency: make([]atomic.Int64, len(latencyBuckets)+1)}
	for _, reason := range dropReasons {
		s.dropped[reason] = new(atomic.Int64)
	}

	return s
}

func (s *Stats) drop(reason string, n int) {
	s.dropped[reason].Add(int64(n))
}

func (s *Stats) observe(d time.Duration) {
	s.requests.Add(1)
	s.nanos.Add(int64(d))
	i, _ := slices.BinarySearch(latencyBuckets, d)
	s.latency[i].Add(1)
}

// Accepted is the number of events handed to the sink.
func (s *Stats) Accepted() int64 {
	return s.accepted.Load()
}

func (s *Stats) Dropped(reason string) int64 {
	return s.dropped[reason].Load()
}

func (s *Stats) WriteMetrics(w io.Writer) {
	fmt.Fprintf(w, "ingest_events_accepted_total %d\n", s.accepted.Load())
	for _, reason := range dropReasons {
		fmt.Fprintf(w, "ingest_events_dropped_total{reason=%q} %d\n", reason, s.dropped[reason].Load())
	}

	var cumulative int64
	for i, bound := range latencyBuckets {
		cumulative += s.latency[i].Load()
		fmt.Fprintf(w, "ingest_request_seconds_bucket{le=\"%g\"} %d\n", bound.Seconds(), cumulative)
	}
	cumulative += s.latency[len(latencyBuckets)].Load()
	fmt.Fprintf(w, "ingest_request_seconds_bucket{le=\"+Inf\"} %d\n", cumulative)
	fmt.Fprintf(w, "ingest_request_seconds_sum %g\n", time.Duration(s.nanos.Load()).Seconds())
	fmt.Fprintf(w, "ingest_request_seconds_count %d\n", s.requests.Load())
}

// MetricsWriter appends Prometheus text-format lines to /metrics.
type MetricsWriter interface {
	WriteMetrics(w io.Writer)
}

func (s *Server) serveMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "ingest_sites %d\n", s.opts.Sites.Len())
	s.stats.WriteMetrics(w)
	for _, m := range s.opts.Metrics {
		m.WriteMetrics(w)
	}
}
