package ingest

import (
	"net/url"
	"time"

	"app/pkg/events"
)

// Sessions remembers each live session in a bounded cache: how it arrived
// and how far its current visit got. Only this process knows, so a restart
// or an eviction starts a visit anew.
type Sessions struct {
	live *Cache[uint64, session]
}

type session struct {
	touch      Touch
	seen       int64 // unix seconds of the latest event
	visitStart int64 // unix seconds of the current visit's first event
	done       events.Firsts
}

func NewSessions(capacity int) *Sessions {
	return &Sessions{live: NewCache[uint64, session](capacity)}
}

// sessionIdle ends a visit. Yesterday's salt bridges only sessions live
// across midnight, so Tier 1 ids never link visits a day apart.
const sessionIdle = 30 * time.Minute

func (s *Sessions) Known(id uint64) bool {
	_, ok := s.live.Get(id)
	return ok
}

// Live reports whether the session saw an event within sessionIdle of now.
func (s *Sessions) Live(id uint64, now time.Time) bool {
	current, ok := s.live.Get(id)
	return ok && now.Sub(time.Unix(current.seen, 0)) < sessionIdle
}

// Follow stamps e with what the session's earlier events tell: how it
// arrived and which visit it belongs to. A page view that arrives with a
// campaign, click id or external referrer starts a new touch (last
// non-direct touch wins); every other event keeps the session's touch, and
// a session that starts without one is direct. Only page views count as
// arrivals: a product view on the landing page carries the same campaign
// URL but no referrer, and must not wipe the one the page view brought.
func (s *Sessions) Follow(e *events.Event, page *url.URL, referrer, siteDomain string) {
	current, known := s.live.Get(e.SessionID)
	if page != nil && e.Name == events.PageView {
		if arrived, ok := arrival(page, referrer, siteDomain); ok {
			current.touch, known = arrived, true
		}
	}
	if !known {
		current.touch = Touch{Acquisition: events.Direct, Landing: e.Path}
	}

	current.visit(e)
	s.live.Put(e.SessionID, current)
	current.touch.stamp(e)
}

// visit places e in the session's current visit, or starts the next one
// after a pause of sessionIdle. Each visit lands on its own first page; the
// way the session arrived carries over.
func (s *session) visit(e *events.Event) {
	at := e.Timestamp.Unix()
	if s.seen == 0 || time.Duration(at-s.seen)*time.Second >= sessionIdle {
		s.visitStart, s.done = at, 0
	}

	e.VisitStart, e.Firsts = time.Unix(s.visitStart, 0), s.done.After(e.Name)
	s.done |= e.Firsts
	s.seen = max(s.seen, at)
	if e.Firsts.Has(events.FirstPageView) {
		s.touch.Landing = e.Path
	}
}
