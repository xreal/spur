package ingest

import (
	"fmt"
	"testing"
	"time"

	"app/clickhouse/chtest"
	"app/ingest/sink"
	"app/pkg/events"
)

func TestTheFiftyFirstValueOfAPropLandsInOther(t *testing.T) {
	shop := newShop(t)
	signup := func(source string) string {
		return `{"site":"pk_shop","events":[{"name":"newsletter_signup","source":"` + source + `","placement":"footer"}]}`
	}
	for i := range events.MaxPropValues + 1 {
		shop.post("/e", signup(fmt.Sprint("campaign_", i)))
	}
	shop.post("/e", signup("campaign_0"))

	stored := shop.sink.all()
	if got := stored[events.MaxPropValues].Props; got["source"] != events.OtherPropValue || got["placement"] != "footer" {
		t.Fatalf("the 51st value kept %v, want source (other) beside an untouched key", got)
	}
	if got := stored[events.MaxPropValues+1].Props["source"]; got != "campaign_0" {
		t.Fatalf("a value seen before became %q", got)
	}

	url, conn := chtest.Database(t)
	writer, err := sink.OpenClickHouse(t.Context(), url, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	batch := events.NewColumns()
	for _, e := range stored {
		batch.Append(&e)
	}
	if err := writer.Write(t.Context(), "props", batch); err != nil {
		t.Fatal(err)
	}

	var values, other uint64
	if err := conn.QueryRow(t.Context(), `
		SELECT uniqExactIf(prop_value, prop_value != '(other)'), sumIf(events, prop_value = '(other)')
		FROM custom_event_props_hourly WHERE site_id = 1 AND prop_key = 'source'`).Scan(&values, &other); err != nil {
		t.Fatal(err)
	}
	if values != events.MaxPropValues || other != 1 {
		t.Errorf("the rollup holds %d values and %d (other), want %d and 1", values, other, events.MaxPropValues)
	}
}

func TestPropValuesStartOverEachDay(t *testing.T) {
	var values propValues
	at := time.Date(2026, 12, 11, 23, 0, 0, 0, time.UTC)
	signup := func(at time.Time, source string) string {
		e := events.Event{Name: "newsletter_signup", Timestamp: at, Props: events.Props{"source": source}}
		values.bound(&e)
		return e.Props["source"]
	}
	for i := range events.MaxPropValues {
		signup(at, fmt.Sprint("campaign_", i))
	}

	if got := signup(at, "late"); got != events.OtherPropValue {
		t.Fatalf("a full day admitted %q", got)
	}
	if got := signup(at.Add(2*time.Hour), "late"); got != "late" {
		t.Fatalf("the next day refused %q", got)
	}
	if got := signup(at.Add(30*time.Minute), "straggler"); got != "straggler" {
		t.Fatalf("an event from before midnight counts against the new day, got %q", got)
	}
}

// BenchmarkPropValues bounds the props of a custom event whose values the
// site has seen before, the path nearly every event takes.
func BenchmarkPropValues(b *testing.B) {
	var values propValues
	e := events.Event{Name: "size_guide_open", Timestamp: testNow, Props: events.Props{"category": "shoes", "result": "size_up", "placement": "pdp"}}
	values.bound(&e)

	b.ReportAllocs()
	for b.Loop() {
		values.bound(&e)
	}
}
