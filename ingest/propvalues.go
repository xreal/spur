package ingest

import (
	"hash/maphash"
	"maps"
	"sync"
	"sync/atomic"

	"app/pkg/events"
)

// maxPropSlots bounds the event and key pairs a site may fill in one day,
// so a script inventing keys cannot grow the sets without end.
const maxPropSlots = MaxCustomNames * events.MaxPropKeys

// propValues keeps a site's custom event props to events.MaxPropValues
// distinct values per event, key and UTC day; every further value becomes
// events.OtherPropValue. Like nameSet, reads go through immutable snapshots
// and the mutex only serializes the first sighting of a value. The sets
// start empty after a restart, so later values of that day may still find
// room.
type propValues struct {
	today atomic.Pointer[propDay]
	mu    sync.Mutex
}

type propDay struct {
	day   int64
	slots map[propSlot]*valueSet
}

type propSlot struct {
	name events.Name
	key  string
}

// valueSet remembers hashes, not values: 50 strings of up to 512 bytes per
// slot would cost far more memory than the cap is worth.
type valueSet struct {
	hashes atomic.Pointer[map[uint64]struct{}]
}

var valueSeed = maphash.MakeSeed()

func (p *propValues) bound(e *events.Event) {
	if e.Name.Builtin() || len(e.Props) == 0 {
		return
	}

	day := e.Timestamp.Unix() / 86400
	for key, value := range e.Props {
		if !p.admit(day, propSlot{e.Name, key}, maphash.String(valueSeed, value)) {
			e.Props[key] = events.OtherPropValue
		}
	}
}

func (p *propValues) admit(day int64, slot propSlot, value uint64) bool {
	// A late event from before midnight counts against the new day's set.
	if today := p.today.Load(); today != nil && today.day >= day {
		set := today.slots[slot]
		switch {
		case set.has(value):
			return true
		case set.full():
			return false
		}
	}

	return p.add(day, slot, value)
}

func (p *propValues) add(day int64, slot propSlot, value uint64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	today := p.today.Load()
	if today == nil || today.day < day {
		today = &propDay{day: day, slots: map[propSlot]*valueSet{}}
		p.today.Store(today)
	}

	set, ok := today.slots[slot]
	if !ok {
		if len(today.slots) >= maxPropSlots {
			return false
		}
		set = &valueSet{}
		slots := maps.Clone(today.slots)
		slots[slot] = set
		p.today.Store(&propDay{day: today.day, slots: slots})
	}

	return set.add(value)
}

func (s *valueSet) has(value uint64) bool {
	if s == nil {
		return false
	}
	_, ok := (*s.load())[value]

	return ok
}

func (s *valueSet) full() bool {
	return s != nil && len(*s.load()) >= events.MaxPropValues
}

// add runs under propValues.mu.
func (s *valueSet) add(value uint64) bool {
	known := *s.load()
	if _, ok := known[value]; ok {
		return true
	}
	if len(known) >= events.MaxPropValues {
		return false
	}

	grown := make(map[uint64]struct{}, len(known)+1)
	maps.Copy(grown, known)
	grown[value] = struct{}{}
	s.hashes.Store(&grown)

	return true
}

var noValues = map[uint64]struct{}{}

func (s *valueSet) load() *map[uint64]struct{} {
	if hashes := s.hashes.Load(); hashes != nil {
		return hashes
	}

	return &noValues
}
