package analytics_test

import (
	"math"
	"testing"
	"time"

	"app/analytics"
	"app/analytics/catalog"
)

func TestThePropsRollupAddsUpToTheRawEvents(t *testing.T) {
	clickhouse, conn := open(t)
	at := func(hour int) time.Time { return monday.In(time.UTC).Add(time.Duration(hour) * time.Hour) }
	guide := func(session uint64, hour int, category string, seconds int64) event {
		return event{site: 7, at: at(hour), name: "size_guide_open", session: session, props: map[string]string{"category": category, "result": "size_up"}, value: seconds * 100}
	}
	track(t, conn,
		guide(1, 9, "shoes", 30),
		guide(1, 9, "shoes", 45),
		guide(2, 14, "shoes", 15),
		guide(2, 30, "bags", 60),
		guide(3, 31, "(other)", 10),
		event{site: 7, at: at(10), name: "size_guide_open", session: 4},
		event{site: 7, at: at(10), name: "outbound_click", session: 4, props: map[string]string{"category": "shoes"}},
		event{site: 8, at: at(10), name: "size_guide_open", session: 5, props: map[string]string{"category": "shoes"}, value: 9900},
	)
	read := func(metric string) []catalog.Row {
		t.Helper()
		series, err := clickhouse.Metric(t.Context(), 7, "EUR", week, catalog.Query{Metric: metric, Event: "size_guide_open", Unit: catalog.Seconds, By: catalog.Prop, Prop: "category"})
		must(t, err)
		return series.Rows
	}

	equal(t, "events", read("event_count"), []catalog.Row{{Key: "shoes", Value: 3}, {Key: "(other)", Value: 1}, {Key: "bags", Value: 1}})
	equal(t, "sessions", read("event_sessions"), []catalog.Row{{Key: "shoes", Value: 2}, {Key: "(other)", Value: 1}, {Key: "bags", Value: 1}})
	equal(t, "seconds", read("event_value_sum"), []catalog.Row{{Key: "shoes", Value: 90}, {Key: "bags", Value: 60}, {Key: "(other)", Value: 10}})

	total, err := clickhouse.Metric(t.Context(), 7, "EUR", week, catalog.Query{Metric: "event_count", Event: "size_guide_open"})
	must(t, err)
	equal(t, "every event, with props or without", total.Rows, []catalog.Row{{Key: "", Value: 6}})

	offered, err := clickhouse.CustomEvents(t.Context(), 7, week)
	must(t, err)
	equal(t, "the site's own events for the pickers", offered, []analytics.CustomEvent{{Name: "size_guide_open", Props: []string{"category", "result"}}})
}

func TestTheMedianAndP95OfAKnownSetOfValues(t *testing.T) {
	clickhouse, conn := open(t)
	var configured []event
	for seconds := range int64(100) {
		at := monday.In(time.UTC).Add(time.Duration(seconds%24) * time.Hour)
		configured = append(configured, event{site: 7, at: at, name: "configurator_done", session: uint64(seconds), value: (seconds + 1) * 100})
	}
	// Without a value, and in another shop: neither may move a percentile.
	configured = append(configured,
		event{site: 7, day: monday, name: "configurator_done", session: 1},
		event{site: 8, day: monday, name: "configurator_done", session: 1, value: 1_000_000},
	)
	track(t, conn, configured...)
	read := func(metric string) analytics.Series {
		t.Helper()
		series, err := clickhouse.Metric(t.Context(), 7, "EUR", week, catalog.Query{Metric: metric, Event: "configurator_done", Unit: catalog.Seconds})
		must(t, err)
		return series
	}

	median := read("event_value_median")
	equal(t, "median", median.Rows, []catalog.Row{{Value: 50}})
	equal(t, "format", median.Format, catalog.Duration)
	equal(t, "p95", read("event_value_p95").Rows, []catalog.Row{{Value: 95}})
	equal(t, "average", read("event_value_average").Rows, []catalog.Row{{Value: 50.5}})
	equal(t, "sum", read("event_value_sum").Rows, []catalog.Row{{Value: 5050}})
}

func TestSessionsWithAndWithoutAnEventMakeUpTheWhole(t *testing.T) {
	clickhouse, conn := open(t)
	var visits []event
	for session := range uint64(10) {
		visits = append(visits, event{site: 7, day: monday, name: "page_view", session: session + 1})
	}
	track(t, conn, visits...)
	track(t, conn,
		event{site: 7, day: monday, name: "size_guide_open", session: 1},
		event{site: 7, day: monday, name: "size_guide_open", session: 1},
		event{site: 7, day: monday, name: "size_guide_open", session: 2},
		event{site: 7, day: monday, name: "size_guide_open", session: 3},
		event{site: 7, day: monday, name: "purchase", session: 1, value: 5000, currency: "EUR"},
		event{site: 7, day: monday, name: "purchase", session: 2, value: 4000, currency: "EUR"},
		event{site: 7, day: monday, name: "purchase", session: 4, value: 3500, currency: "EUR"},
		// A purchase in another currency converts, but adds no euros.
		event{site: 7, day: monday, name: "purchase", session: 5, value: 9999, currency: "USD"},
		event{site: 8, day: monday, name: "size_guide_open", session: 11},
		event{site: 8, day: monday, name: "purchase", session: 11, value: 7777, currency: "EUR"},
	)
	read := func(metric string, period analytics.Period) analytics.Series {
		t.Helper()
		series, err := clickhouse.Metric(t.Context(), 7, "EUR", period, catalog.Query{Metric: metric, Event: "size_guide_open", By: catalog.Presence})
		must(t, err)
		return series
	}

	conversion := read("event_conversion", week).Rows
	with, without := conversion[0], conversion[1]
	equal(t, "rows", []string{with.Key, without.Key}, []string{"with", "without"})
	near(t, "with", with.Value, 2.0/3)
	near(t, "without", without.Value, 2.0/7)
	near(t, "together the whole", 3.0/10*with.Value+7.0/10*without.Value, 4.0/10)

	equal(t, "revenue per session", read("event_revenue_per_session", week).Rows, []catalog.Row{
		{Key: "with", Value: 9000.0 / 3}, {Key: "without", Value: 3500.0 / 7},
	})

	rate, err := clickhouse.Metric(t.Context(), 7, "EUR", week, catalog.Query{Metric: "event_rate", Event: "size_guide_open"})
	must(t, err)
	equal(t, "per 100 sessions", rate.Rows, []catalog.Row{{Value: 40}})

	share, err := clickhouse.Metric(t.Context(), 7, "EUR", week, catalog.Query{Metric: "event_sessions", Event: "size_guide_open",
		Combine: &catalog.Combination{Op: catalog.PercentOf, Metric: "sessions"}})
	must(t, err)
	equal(t, "derived: sessions with the event of all sessions", share.Rows, []catalog.Row{{Value: 0.3}})
	equal(t, "derived unit", share.Format, catalog.Percent)

	half := analytics.LastDays(tuesday, 180)
	equal(t, "days read", read("event_conversion", half).Period, analytics.LastDays(tuesday, 90))
}

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}
