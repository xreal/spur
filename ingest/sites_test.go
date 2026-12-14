package ingest

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app/pkg/events"
)

func TestAFloodingSiteIsThrottledAloneWithoutHurtingItsNeighbours(t *testing.T) {
	shop := newShop(t, func(o *Options) { o.Rate = Rate{Events: 10, Burst: 5} })
	batch := func(site, host string) string {
		return `{"site":"` + site + `","events":[{"name":"page_view","url":"https://` + host + `/"}]}`
	}

	for range 5 {
		expectStatus(t, shop.post("/e", batch("pk_shop", "shop.example")), http.StatusNoContent)
	}
	expectStatus(t, shop.post("/e", batch("pk_shop", "shop.example")), http.StatusTooManyRequests)
	expectStatus(t, shop.post("/e", batch("pk_full", "full.example")), http.StatusNoContent)

	if shop.server.Stats().Dropped(dropRate) != 1 {
		t.Errorf("rate drops = %d", shop.server.Stats().Dropped(dropRate))
	}
}

func TestTheBucketRefillsAtTheConfiguredRate(t *testing.T) {
	var l limiter
	rate := Rate{Events: 100, Burst: 10}
	now := time.Unix(0, 0)

	if !l.allow(now, 10, rate) || l.allow(now, 1, rate) {
		t.Fatal("the burst must be usable at once and no more")
	}
	if !l.allow(now.Add(10*time.Millisecond), 1, rate) {
		t.Fatal("one event must be allowed after one interval")
	}
}

func TestTheBucketHoldsUnderConcurrency(t *testing.T) {
	var l limiter
	var allowed atomic.Int64
	var wg sync.WaitGroup
	now := time.Unix(0, 0)

	for range 32 {
		wg.Go(func() {
			for range 100 {
				if l.allow(now, 1, Rate{Events: 1000, Burst: 500}) {
					allowed.Add(1)
				}
			}
		})
	}
	wg.Wait()

	if allowed.Load() != 500 {
		t.Fatalf("allowed %d of 3200 at one instant, want exactly the burst of 500", allowed.Load())
	}
}

func TestCustomEventNamesAreCappedPerSite(t *testing.T) {
	shop := newShop(t)
	for i := range MaxCustomNames + 1 {
		shop.post("/e", fmt.Sprintf(`{"site":"pk_shop","events":[{"name":"custom_%d"}]}`, i))
	}
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"add_to_cart","sku":"A"}]}`)
	shop.post("/e", `{"site":"pk_full","events":[{"name":"custom_new"}]}`)
	shop.post("/e", `{"site":"pk_shop","events":[{"name":"custom_7"}]}`)

	stored := map[string]int{}
	for _, e := range shop.sink.all() {
		stored[fmt.Sprint(e.SiteID, ":", strings.SplitN(string(e.Name), "_", 2)[0])]++
	}
	if stored["1:custom"] != MaxCustomNames+1 || stored["1:add"] != 1 || stored["2:custom"] != 1 {
		t.Fatalf("stored = %v: the 101st name must be refused, known names, built-ins and other sites kept", stored)
	}
	if shop.server.Stats().Dropped(dropCapped) != 1 {
		t.Errorf("capped = %d", shop.server.Stats().Dropped(dropCapped))
	}
}

func TestBuiltinNamesNeverCountAgainstTheCap(t *testing.T) {
	var set nameSet
	for range 2 * MaxCustomNames {
		if !set.admit(events.PageView) {
			t.Fatal("a built-in name was refused")
		}
	}
	if set.names.Load() != nil {
		t.Fatal("built-in names were recorded as custom names")
	}
}
