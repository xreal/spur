package events

// Firsts marks what an event did first in its visit. Stamped by the ingest,
// which remembers each live visit, they let rollups count visits and how far
// each got with plain sums instead of keeping a row per visit.
type Firsts uint16

// The bit order is the bitTest position the rollups read; never reorder.
const (
	FirstEvent Firsts = 1 << iota
	FirstPageView
	SecondPageView // the visit did not bounce
	FirstProductView
	FirstAddToCart
	FirstCheckout
	FirstPurchase
)

// Has reports whether every bit of other is set.
func (f Firsts) Has(other Firsts) bool {
	return f&other == other
}

// After returns what an event named name does first in a visit that has
// already done f.
func (f Firsts) After(name Name) Firsts {
	return (FirstEvent | milestone(name, f)) &^ f
}

func milestone(name Name, done Firsts) Firsts {
	switch name {
	case PageView:
		if done.Has(FirstPageView) {
			return SecondPageView
		}
		return FirstPageView
	case ProductView:
		return FirstProductView
	case AddToCart:
		return FirstAddToCart
	case BeginCheckout:
		return FirstCheckout
	case Purchase:
		return FirstPurchase
	}

	return 0
}
