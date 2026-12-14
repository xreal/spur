package events

// Vitals marks which web vitals an event measured. A browser that cannot
// measure one sends none, and a perfect layout shift is 0, so a stored 0
// alone cannot tell a flawless page from an unmeasured one.
type Vitals uint8

// The bit order is the bitTest position the rollups read; never reorder.
const (
	TTFB Vitals = 1 << iota
	LCP
	INP
	CLS
)
