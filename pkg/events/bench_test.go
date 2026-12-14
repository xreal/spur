package events

import (
	"testing"
	"time"
)

// BenchmarkColumnsAppend is the flusher's per-row cost once a shard's
// columns have grown to batch size.
func BenchmarkColumnsAppend(b *testing.B) {
	batch := NewColumns()
	event := Event{
		SiteID: 1, Name: ProductView, Timestamp: time.Unix(1765400000, 0), SessionID: 42, Path: "/p/trail-42",
		SKU: "SKU-42", PriceCents: 8990, Currency: "EUR", Stock: InStock, Country: "DE", City: "Munich",
		Browser: "Chrome", OS: "Android", UTMSource: "google", Acquisition: PaidSearch, Props: Props{},
	}

	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		if i%10_000 == 0 {
			batch.Reset()
		}
		batch.Append(&event)
	}
}
