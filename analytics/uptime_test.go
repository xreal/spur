package analytics_test

import (
	"testing"
	"time"

	"app/analytics"
)

func TestAvailabilityCountsOnlyTheDecidingChecks(t *testing.T) {
	clickhouse, _ := open(t)
	berlin, _ := time.LoadLocation("Europe/Berlin")
	now := tuesday.In(time.UTC).Add(12 * time.Hour)
	at := func(day int, hour, minute int) time.Time {
		return tuesday.AddDays(day).In(time.UTC).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	}
	check := func(site, monitor uint32, checkedAt time.Time, ok, retried bool) analytics.UptimeCheck {
		return analytics.UptimeCheck{SiteID: site, MonitorID: monitor, CheckedAt: checkedAt, OK: ok, Retried: retried, Total: 200 * time.Millisecond}
	}

	run := []analytics.UptimeCheck{
		check(7, 1, at(-60, 9, 0), true, false),
		check(7, 1, at(-1, 8, 0), true, false),
		check(7, 1, at(-1, 8, 1), true, false),
		// Monday 23:30 in UTC is Tuesday in Berlin: a failure the second probe confirmed.
		check(7, 1, at(-1, 23, 30), false, true),
		check(7, 1, at(-1, 23, 30).Add(12*time.Second), false, false),
		// A blip: the confirming probe passed and decides.
		check(7, 1, at(0, 10, 0), false, true),
		check(7, 1, at(0, 10, 0).Add(12*time.Second), true, false),
		check(7, 2, at(0, 11, 0), true, false),
		check(7, 1, at(0, 12, 30), false, false),
		check(8, 1, at(0, 9, 0), false, false),
	}
	must(t, clickhouse.RecordUptimeChecks(t.Context(), "run-1", run))
	// A run resent after a lost acknowledgement counts once.
	must(t, clickhouse.RecordUptimeChecks(t.Context(), "run-1", run))

	history, err := clickhouse.UptimeHistory(t.Context(), 7, analytics.LastDays(tuesday, 90).AsOf(now.In(berlin)))
	must(t, err)

	equal(t, "monitors", len(history), 2)
	first := history[0]
	equal(t, "monitor", first.MonitorID, uint32(1))
	equal(t, "last 24 hours", first.Day, analytics.Availability{Checks: 2, Failed: 1})
	equal(t, "last 30 days", first.Month, analytics.Availability{Checks: 4, Failed: 1})
	equal(t, "90 days", first.Quarter, analytics.Availability{Checks: 5, Failed: 1})
	equal(t, "days", len(first.Days), 90)
	equal(t, "monday", first.Days[88], analytics.UptimeDay{Date: monday, Checks: 2})
	equal(t, "tuesday", first.Days[89], analytics.UptimeDay{Date: tuesday, Checks: 2, Failed: 1})
	equal(t, "a day without checks", first.Days[0], analytics.UptimeDay{Date: tuesday.AddDays(-89)})
	equal(t, "second monitor", history[1].Quarter, analytics.Availability{Checks: 1})
}

func TestLatencyIsHowFastThePassingChecksAnswered(t *testing.T) {
	clickhouse, _ := open(t)
	probes := func(n int, day time.Time, ok bool, total time.Duration) []analytics.UptimeCheck {
		checks := make([]analytics.UptimeCheck, n)
		for i := range checks {
			checks[i] = analytics.UptimeCheck{SiteID: 7, MonitorID: 3, CheckedAt: day.Add(time.Duration(i) * time.Minute), OK: ok, Total: total}
		}
		return checks
	}
	monday9, tuesday9 := monday.In(time.UTC).Add(9*time.Hour), tuesday.In(time.UTC).Add(9*time.Hour)

	var run []analytics.UptimeCheck
	run = append(run, probes(16, monday9, true, 200*time.Millisecond)...)
	run = append(run, probes(2, tuesday9, true, 300*time.Millisecond)...)
	run = append(run, probes(2, tuesday9.Add(time.Hour), true, 900*time.Millisecond)...)
	// A timeout took ten seconds and says nothing about how fast the page is.
	run = append(run, probes(3, tuesday9.Add(2*time.Hour), false, 10*time.Second)...)
	must(t, clickhouse.RecordUptimeChecks(t.Context(), "run-1", run))

	latency, err := clickhouse.UptimeLatency(t.Context(), 7, week)
	must(t, err)

	equal(t, "period", latency.Period, week)
	equal(t, "monitors", len(latency.Monitors), 1)
	monitor := latency.Monitors[0]
	equal(t, "latency", monitor.Latency, analytics.Latency{Checks: 20, P50: 200, P95: 900})
	equal(t, "monday", monitor.Days[0], analytics.LatencyDay{Date: monday, Checks: 16, P50: 200, P95: 200})
	equal(t, "tuesday's checks", monitor.Days[1].Checks, uint64(4))

	empty, err := clickhouse.UptimeLatency(t.Context(), 8, week)
	must(t, err)
	equal(t, "another site", empty.Monitors, []analytics.MonitorLatency{})
}

func TestTrackingTellsWhenEventsLastArrivedAndWhoConsented(t *testing.T) {
	clickhouse, conn := open(t)
	visit := func(session uint64, consented bool, at time.Time) event {
		return event{site: 7, at: at, name: "page_view", session: session, consent: consented}
	}
	track(t, conn,
		visit(1, false, monday.In(time.UTC).Add(9*time.Hour)),
		visit(2, true, monday.In(time.UTC).Add(10*time.Hour)),
		visit(3, true, tuesday.In(time.UTC).Add(14*time.Hour+20*time.Minute)),
		visit(4, true, tuesday.AddDays(3).In(time.UTC).Add(8*time.Hour)),
		event{site: 8, at: tuesday.AddDays(5).In(time.UTC), name: "page_view", session: 9},
	)

	tracking, err := clickhouse.Tracking(t.Context(), 7, week)
	must(t, err)

	equal(t, "visitors", []uint64{tracking.Visitors, tracking.ConsentedVisitors}, []uint64{3, 2})
	equal(t, "last hour", *tracking.LastHour, tuesday.AddDays(3).In(time.UTC).Add(8*time.Hour))

	never, err := clickhouse.Tracking(t.Context(), 9, week)
	must(t, err)
	equal(t, "a site without events", never.LastHour, (*time.Time)(nil))
}
