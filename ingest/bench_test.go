package ingest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"app/pkg/events"
)

type discard struct{ n atomic.Int64 }

func (d *discard) Push(batch []events.Event) bool {
	d.n.Add(int64(len(batch)))
	return true
}

// A typical tracker batch: a landing page view with a campaign and the
// product view that follows it.
const benchBatch = `{"site":"pk_shop","sent":1765400010000,"events":[
 {"name":"page_view","time":1765400009000,"url":"https://shop.example/p/trail-42?utm_source=google&utm_medium=cpc&utm_campaign=winter&gclid=x1","referrer":"https://www.google.de/","ttfb":120},
 {"name":"product_view","time":1765400009500,"url":"https://shop.example/p/trail-42","sku":"SKU-42","price":8990,"currency":"EUR","stock":"1","category":"Shoes"}]}`

func benchServer(b *testing.B) (http.Handler, *discard) {
	b.Helper()
	source, _ := StaticSites("1:pk_shop:shop.example:consent")
	sites := NewSites(source)
	_ = sites.Refresh(b.Context())
	sink := &discard{}
	server := New(Options{Sites: sites, Sink: sink, Identity: NewIdentity([]byte("k")), Now: time.Now})

	return server.Handler(), sink
}

// BenchmarkCollect measures one POST /e end to end inside the handler:
// decode, enrich, attribute, normalize and queue. Two events per op.
func BenchmarkCollect(b *testing.B) {
	handler, sink := benchServer(b)
	agents := []string{
		chromeUA,
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1",
		"Mozilla/5.0 (Linux; Android 14; SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/26.0 Chrome/122.0.0.0 Mobile Safari/537.36",
	}

	var next atomic.Int64
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		w := httptest.NewRecorder()
		for pb.Next() {
			i := next.Add(1)
			r := httptest.NewRequest(http.MethodPost, "/e", strings.NewReader(benchBatch))
			r.RemoteAddr = fmt.Sprintf("198.51.%d.%d:4000", (i>>8)&0xff, i&0xff)
			r.Header.Set("User-Agent", agents[i%3])
			r.Header.Set("Accept-Language", "de-DE,de;q=0.9")
			w.Body.Reset()
			handler.ServeHTTP(w, r)
		}
	})
	b.StopTimer()
	b.ReportMetric(float64(sink.n.Load())/b.Elapsed().Seconds(), "events/s")
}
