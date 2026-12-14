package ingest

import (
	"slices"
	"testing"
	"time"

	"app/pkg/events"
)

func TestAVisitMarksWhatItDidFirstOnce(t *testing.T) {
	shop := newShop(t)
	for _, name := range []string{"page_view", "product_view", "add_to_cart", "add_to_cart", "page_view", "page_view", "begin_checkout", "purchase"} {
		shop.at(testNow, name)
	}

	want := []events.Firsts{
		events.FirstEvent | events.FirstPageView, events.FirstProductView, events.FirstAddToCart, 0,
		events.SecondPageView, 0, events.FirstCheckout, events.FirstPurchase,
	}
	for i, e := range shop.sink.all() {
		if e.Firsts != want[i] {
			t.Errorf("%d. %s marked %b, want %b", i+1, e.Name, e.Firsts, want[i])
		}
		if !e.VisitStart.Equal(testNow) {
			t.Errorf("%d. %s belongs to the visit of %v, want %v", i+1, e.Name, e.VisitStart, testNow)
		}
	}
}

func TestAPauseOfHalfAnHourStartsTheNextVisit(t *testing.T) {
	shop := newShop(t)
	shop.at(testNow, "page_view")
	later := testNow.Add(sessionIdle - time.Second)
	shop.at(later, "page_view")

	if e := shop.sink.last(t); e.Firsts != events.SecondPageView || !e.VisitStart.Equal(testNow) {
		t.Fatalf("a page after %v began a visit: firsts %b, visit of %v", sessionIdle-time.Second, e.Firsts, e.VisitStart)
	}

	next := later.Add(sessionIdle)
	shop.at(next, "page_view")
	e := shop.sink.last(t)
	if e.Firsts != events.FirstEvent|events.FirstPageView || !e.VisitStart.Equal(next) {
		t.Fatalf("a page after a pause of %v continued the visit: firsts %b, visit of %v", sessionIdle, e.Firsts, e.VisitStart)
	}
	if e.SessionID != shop.sink.all()[0].SessionID {
		t.Fatal("the next visit left the session")
	}
}

func TestEachVisitLandsOnItsOwnFirstPageAndKeepsTheSessionsSource(t *testing.T) {
	shop := newShop(t)
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"page_view","url":"https://shop.example/blog/sofas?utm_source=newsletter&utm_medium=email"}]}`)
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"page_view","url":"https://shop.example/p/1"}]}`)

	shop.server.opts.Now = func() time.Time { return testNow.Add(sessionIdle + time.Minute) }
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"page_view","url":"https://shop.example/sale"},{"name":"add_to_cart","url":"https://shop.example/sale","sku":"SKU-1"}]}`)

	landings := []string{}
	for _, e := range shop.sink.all() {
		landings = append(landings, e.LandingPath)
		if e.Acquisition != events.Email {
			t.Errorf("%s arrived through %q, want the session's email", e.Name, e.Acquisition)
		}
	}
	if want := []string{"/blog/sofas", "/blog/sofas", "/sale", "/sale"}; !slices.Equal(landings, want) {
		t.Errorf("landings %v, want %v", landings, want)
	}
}

// at sends one event named name as if the server clock read now.
func (s *shop) at(now time.Time, name string) {
	s.t.Helper()
	s.server.opts.Now = func() time.Time { return now }
	s.post("/e", `{"site":"pk_shop","events":[{"name":"`+name+`","url":"https://shop.example/p/1","sku":"SKU-1"}]}`)
}
