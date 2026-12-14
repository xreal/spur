package ingest

import (
	"bytes"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"hash/maphash"
	"net/http"
	"net/url"
	"sync"
	"time"

	"app/pkg/events"
)

const (
	maxBeaconBytes  = 64 << 10
	maxBeaconEvents = 100
	// OrbCommerce flushes its whole queue (up to 1,000 events) in one POST.
	maxOrbBytes  = 1 << 20
	maxOrbEvents = 1000
	// Events older than this when their batch was sent are stamped as this
	// old: a beacon is not a backfill API.
	maxEventAge = 10 * time.Minute
)

// collect handles the tracker's POST /e.
func (s *Server) collect(w http.ResponseWriter, r *http.Request) {
	var batch beacon
	if !s.decode(w, r, maxBeaconBytes, &batch) {
		return
	}
	if len(batch.Events) == 0 || len(batch.Events) > maxBeaconEvents {
		s.refuse(w, dropMalformed, 1, http.StatusBadRequest)
		return
	}

	site, ok := s.admit(w, r, batch.Site, len(batch.Events))
	if !ok {
		return
	}
	v, ok := s.open(w, r, site, consentSignal{answer: consentOf(batch.Consent), carriesCookie: true}, len(batch.Events))
	if !ok {
		return
	}

	sent := batch.Sent.int(0, 1<<53)
	out := make([]events.Event, 0, len(batch.Events))
	for _, b := range batch.Events {
		e := b.event(site.Currency)
		e.Channel = events.Clip(batch.Channel, events.MaxChannel)
		e.Timestamp = eventTime(v.received, sent, b.Time.int(0, 1<<53))
		if s.prepare(&v, &e, b.ID, b.URL, b.Referrer) {
			out = append(out, e)
		}
	}

	s.deliver(w, &v, out, http.StatusNoContent)
}

// collectOrb handles OrbCommerce storefront events: POST /e/orb?site=pk_…
// with an optional &channel=. The listener omits credentials, so these
// events stay cookieless and join spur.js events through the session id.
func (s *Server) collectOrb(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	var batch []orbEvent
	if !s.decode(w, r, maxOrbBytes, &batch) {
		return
	}
	if len(batch) == 0 || len(batch) > maxOrbEvents {
		s.refuse(w, dropMalformed, 1, http.StatusBadRequest)
		return
	}

	site, ok := s.admit(w, r, query.Get("site"), len(batch))
	if !ok {
		return
	}
	allowOrigin(w, r)
	v, ok := s.open(w, r, site, consentSignal{}, len(batch))
	if !ok {
		return
	}

	// Orb stamps client-clock times and no send time: its newest event
	// stands in for the moment the batch left the browser.
	var sent int64
	for _, o := range batch {
		sent = max(sent, o.at().UnixMilli())
	}

	out := make([]events.Event, 0, len(batch))
	for _, o := range batch {
		if !o.countsFor(site) {
			s.stats.drop(dropNotLive, 1)
			continue
		}
		e, ok := o.event()
		if !ok {
			continue
		}
		e.Channel = events.Clip(query.Get("channel"), events.MaxChannel)
		e.Timestamp = eventTime(v.received, sent, o.at().UnixMilli())
		if s.prepare(&v, &e, o.ID, "", "") {
			out = append(out, e)
		}
	}

	// A refusal makes OrbCommerce retry the batch; ids make that safe.
	s.deliver(w, &v, out, http.StatusServiceUnavailable)
}

// preflightOrb answers the CORS preflight OrbCommerce's JSON POST causes.
func (s *Server) preflightOrb(w http.ResponseWriter, r *http.Request) {
	site, ok := s.opts.Sites.ByKey(r.URL.Query().Get("site"))
	if !ok || !site.AllowsOrigin(r.Header.Get("Origin")) {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	allowOrigin(w, r)
	w.Header().Set("Access-Control-Allow-Methods", "POST")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Max-Age", "7200")
	w.WriteHeader(http.StatusNoContent)
}

func allowOrigin(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Add("Vary", "Origin")
	}
}

var bodies = sync.Pool{New: func() any { return new(bytes.Buffer) }}

func (s *Server) decode(w http.ResponseWriter, r *http.Request, limit int64, into any) bool {
	body := bodies.Get().(*bytes.Buffer)
	body.Reset()
	defer func() {
		// An Orb batch can grow a buffer to 1 MiB; let those go.
		if body.Cap() <= maxBeaconBytes {
			bodies.Put(body)
		}
	}()

	if _, err := body.ReadFrom(http.MaxBytesReader(w, r.Body, limit)); err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			s.refuse(w, dropOversized, 1, http.StatusRequestEntityTooLarge)
		} else {
			s.refuse(w, dropMalformed, 1, http.StatusBadRequest)
		}
		return false
	}
	if err := json.Unmarshal(body.Bytes(), into); err != nil {
		s.refuse(w, dropMalformed, 1, http.StatusBadRequest)
		return false
	}

	return true
}

// admit finds the site and checks its origin and rate before any work is
// spent on the batch.
func (s *Server) admit(w http.ResponseWriter, r *http.Request, key string, n int) (*Site, bool) {
	site, ok := s.opts.Sites.ByKey(key)
	switch {
	case !ok:
		s.refuse(w, dropUnknown, n, http.StatusNotFound)
	case !site.AllowsOrigin(r.Header.Get("Origin")):
		s.refuse(w, dropOrigin, n, http.StatusForbidden)
	case !site.limits.rate.allow(s.opts.Now(), n, s.opts.Rate):
		s.refuse(w, dropRate, n, http.StatusTooManyRequests)
	default:
		return site, true
	}

	return nil, false
}

// open builds the visit. Bots get the same 204 a shopper gets, so nothing
// tells them they were filtered.
func (s *Server) open(w http.ResponseWriter, r *http.Request, site *Site, signal consentSignal, n int) (visit, bool) {
	v, err := s.visit(r, site, signal)
	switch {
	case errors.Is(err, errBot):
		s.refuse(w, dropBot, n, http.StatusNoContent)
	case err != nil:
		s.refuse(w, dropEdge, n, http.StatusForbidden)
	default:
		return v, true
	}

	return v, false
}

// prepare turns one payload into a storable event, or counts why not.
func (s *Server) prepare(v *visit, e *events.Event, id, pageURL, referrer string) bool {
	if !s.claim(v, id) {
		return false
	}

	v.stamp(e)
	s.follow(v, e, pageURL, referrer)

	return s.storable(v.site, e)
}

// claim reserves a client-supplied id, so a retried batch is stored once.
func (s *Server) claim(v *visit, id string) bool {
	if id == "" {
		return true
	}

	key := dedupKey(v.site.ID, id)
	if !s.seen.Add(key, struct{}{}) {
		s.stats.drop(dropDuplicate, 1)
		return false
	}
	v.ids = append(v.ids, key)

	return true
}

func (s *Server) follow(v *visit, e *events.Event, pageURL, referrer string) {
	var page *url.URL
	if pageURL != "" {
		if u, err := url.Parse(pageURL); err == nil {
			page = u
			e.Path = events.Clip(u.EscapedPath(), events.MaxPath)
		}
	}

	s.sessions.Follow(e, page, referrer, v.site.Domain)
}

// storable validates the event and keeps a site within its custom names
// and prop values.
func (s *Server) storable(site *Site, e *events.Event) bool {
	if err := e.Normalize(); err != nil {
		s.stats.drop(dropInvalid, 1)
		return false
	}
	if !site.limits.names.admit(e.Name) {
		s.stats.drop(dropCapped, 1)
		return false
	}
	site.limits.values.bound(e)

	return true
}

func (s *Server) deliver(w http.ResponseWriter, v *visit, batch []events.Event, refusal int) {
	stored := len(batch) > 0 && s.opts.Sink.Push(batch)
	v.answerCookie(w, stored)

	if len(batch) > 0 && !stored {
		// Unclaim the ids, or the client's retry would be dropped as a duplicate.
		for _, key := range v.ids {
			s.seen.Delete(key)
		}
		s.refuse(w, dropOverflow, len(batch), refusal)
		return
	}

	s.stats.accepted.Add(int64(len(batch)))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) refuse(w http.ResponseWriter, reason string, n, status int) {
	s.stats.drop(reason, n)
	w.WriteHeader(status)
}

var dedupSeed = maphash.MakeSeed()

// dedupKey scopes a client-supplied id to its site, so one shop's ids can
// never suppress another's.
func dedupKey(site uint32, id string) uint64 {
	var h maphash.Hash
	h.SetSeed(dedupSeed)
	_ = binary.Write(&h, binary.LittleEndian, site)
	_, _ = h.WriteString(id)

	return h.Sum64()
}

// eventTime stamps an event at the server's clock minus how long before
// sending the browser saw it, which cancels out a wrong client clock.
func eventTime(received time.Time, sent, at int64) time.Time {
	if sent <= 0 || at <= 0 {
		return received
	}

	age := time.Duration(sent-at) * time.Millisecond

	return received.Add(-min(max(age, 0), maxEventAge))
}
