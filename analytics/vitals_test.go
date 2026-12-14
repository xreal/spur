package analytics_test

import (
	"testing"
	"time"

	"go.laravel.com/date"

	"app/analytics"
	"app/pkg/events"
)

func loads(n int, load event) []event {
	rows := make([]event, n)
	for i := range rows {
		rows[i] = load
	}

	return rows
}

func TestAFlawlessLayoutShiftCountsAndAnUnmeasuredOneDoesNot(t *testing.T) {
	clickhouse, conn := open(t)
	measured := event{site: 7, day: monday, name: "engagement", vitals: events.CLS}
	// Firefox measures LCP but no layout shift: its cls_milli is 0 too.
	firefox := event{site: 7, day: monday, name: "engagement", vitals: events.LCP, lcp: 1200}
	track(t, conn, append(append(loads(3, measured), event{site: 7, day: monday, name: "engagement", vitals: events.CLS, cls: 300}), loads(5, firefox)...)...)

	summary, err := clickhouse.VitalsSummary(t.Context(), 7, week, analytics.VitalsFilter{})
	must(t, err)

	equal(t, "cls", summary.Current.CLS, analytics.Reading{P50: 0, P75: 0, P95: 0.3, Good: 3, Poor: 1, Rating: analytics.RatedGood})
	equal(t, "lcp loads", summary.Current.LCP.Samples(), uint64(5))
	equal(t, "inp", summary.Current.INP, analytics.Reading{})
}

func TestVitalsRateTheSeventyFifthPercentileAndCountEveryLoad(t *testing.T) {
	clickhouse, conn := open(t)
	saturday := monday.AddDays(-2)
	shop := func(day date.Date, lcp uint16) event {
		return event{site: 7, day: day, name: "engagement", channel: "de", device: events.Mobile, vitals: events.LCP, lcp: lcp}
	}

	var rows []event
	for _, day := range []date.Date{monday, tuesday} {
		rows = append(rows, loads(8, shop(day, 1800))...)
		rows = append(rows, shop(day, 3000), shop(day, 5000))
	}
	rows = append(rows, loads(4, event{site: 7, day: tuesday, name: "engagement", channel: "de", device: events.Mobile, vitals: events.INP, inp: 300})...)
	rows = append(rows, loads(2, event{site: 7, day: monday, name: "page_view", channel: "de", device: events.Mobile, vitals: events.TTFB, ttfb: 500})...)
	rows = append(rows, loads(4, shop(saturday, 1200))...)
	// Slow loads outside the mobile "de" store, and a neighbour's.
	desktop, austria := shop(monday, 6000), shop(monday, 6000)
	desktop.device, austria.channel = events.Desktop, "at"
	rows = append(rows, append(loads(5, desktop), loads(3, austria)...)...)
	rows = append(rows, event{site: 8, day: monday, name: "engagement", vitals: events.LCP, lcp: 9000})
	track(t, conn, rows...)

	mobile, err := clickhouse.VitalsSummary(t.Context(), 7, week, analytics.VitalsFilter{Channel: "de", Device: analytics.Mobile})
	must(t, err)

	lcp := mobile.Current.LCP
	equal(t, "lcp", lcp, analytics.Reading{P50: 1800, P75: 1800, P95: 5000, Good: 16, NeedsImprovement: 2, Poor: 2, Rating: analytics.RatedGood})
	equal(t, "good share", lcp.GoodShare(), 0.8)
	equal(t, "inp", mobile.Current.INP, analytics.Reading{P50: 300, P75: 300, P95: 300, NeedsImprovement: 4, Rating: analytics.RatedNeedsImprovement})
	equal(t, "ttfb", mobile.Current.TTFB, analytics.Reading{P50: 500, P75: 500, P95: 500, Good: 2, Rating: analytics.RatedGood})
	equal(t, "assessment", mobile.Current.Assessment, analytics.CoreVitalsFailed)
	// Without interactions to measure, the shop is judged by what was measured.
	equal(t, "previous", mobile.Previous, analytics.Vitals{
		LCP:        analytics.Reading{P50: 1200, P75: 1200, P95: 1200, Good: 4, Rating: analytics.RatedGood},
		Assessment: analytics.CoreVitalsPassed,
	})

	equal(t, "dates", []date.Date{mobile.Days[0].Date, mobile.Days[1].Date}, []date.Date{monday, tuesday})
	equal(t, "monday's p75", mobile.Days[0].Current.LCP.P75, 1800.0)
	equal(t, "monday's loads", mobile.Days[0].Current.LCP.Samples(), uint64(10))
	equal(t, "monday's interactions", mobile.Days[0].Current.INP.Samples(), uint64(0))
	equal(t, "tuesday's interactions", mobile.Days[1].Current.INP.Samples(), uint64(4))
	equal(t, "saturday", mobile.Days[0].Previous.LCP.Samples(), uint64(4))

	all, err := clickhouse.VitalsSummary(t.Context(), 7, week, analytics.VitalsFilter{Device: "toaster"})
	must(t, err)
	equal(t, "unknown device keeps all", all.Filter, analytics.VitalsFilter{})
	equal(t, "all loads", []uint64{all.Current.LCP.Good, all.Current.LCP.NeedsImprovement, all.Current.LCP.Poor}, []uint64{16, 2, 10})
	equal(t, "all rated", all.Current.LCP.Rating, analytics.RatedPoor)
}

func TestSlowestPagesRankByTheirSeventyFifthPercentile(t *testing.T) {
	clickhouse, conn := open(t)
	load := func(site uint32, path string, lcp uint16) event {
		return event{site: site, day: monday, name: "engagement", path: path, vitals: events.LCP, lcp: lcp}
	}
	home := load(7, "/", 1500)
	home.vitals, home.inp = events.LCP|events.INP, 80
	landing := event{site: 7, day: tuesday, name: "page_view", path: "/checkout", vitals: events.TTFB, ttfb: 900}

	rows := append(loads(4, load(7, "/checkout", 4200)), loads(2, landing)...)
	rows = append(rows, loads(5, home)...)
	rows = append(rows, load(7, "/rare", 9000), load(8, "/checkout", 9999))
	track(t, conn, rows...)

	pages, err := clickhouse.SlowestPages(t.Context(), 7, week, analytics.VitalsFilter{}, 3, 10)
	must(t, err)

	inp, ttfb := 80.0, 900.0
	equal(t, "pages", pages, []analytics.PageVitals{
		{Path: "/checkout", Loads: 4, LCP: 4200, TTFB: &ttfb},
		{Path: "/", Loads: 5, LCP: 1500, INP: &inp},
	})
}

func TestSlowLandingPagesConvertWorse(t *testing.T) {
	clickhouse, conn := open(t)
	at := func(day date.Date, hour, minute int) time.Time {
		return day.In(time.UTC).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	}
	visit := func(session uint64, start time.Time, lcps ...uint16) []event {
		var rows []event
		for i, lcp := range lcps {
			e := event{site: 7, at: start.Add(time.Duration(i) * time.Minute), name: "engagement", session: session, visit: start, lcp: lcp}
			if lcp > 0 {
				e.vitals = events.LCP
			}
			rows = append(rows, e)
		}
		return rows
	}
	bought := func(session uint64, start, when time.Time) event {
		return event{site: 7, at: when, name: "purchase", session: session, visit: start, firsts: events.FirstPurchase}
	}
	morning, late := at(monday, 9, 0), at(tuesday, 23, 50)
	longAgo := at(tuesday.AddDays(-40), 9, 0)

	var rows []event
	rows = append(rows, visit(1, morning, 1200)...)
	rows = append(rows, bought(1, morning, morning.Add(time.Hour)))
	rows = append(rows, visit(2, morning, 1400)...)
	// Only the landing page's paint counts, not the next page's.
	rows = append(rows, visit(3, morning, 2000, 5000)...)
	rows = append(rows, visit(4, morning, 4500)...)
	rows = append(rows, bought(4, morning, morning.Add(time.Minute)))
	// Safari measures no LCP.
	rows = append(rows, visit(5, morning, 0)...)
	rows = append(rows, bought(5, morning, morning.Add(time.Minute)))
	// Bought after midnight, in a visit that began in the period.
	rows = append(rows, visit(6, late, 3000)...)
	rows = append(rows, bought(6, late, late.Add(20*time.Minute)))
	rows = append(rows, visit(7, longAgo, 1000)...)
	rows = append(rows, bought(7, longAgo, longAgo.Add(time.Minute)))
	neighbour := visit(8, morning, 1000)
	neighbour[0].site = 8
	track(t, conn, append(rows, neighbour...)...)

	report, err := clickhouse.SpeedConversion(t.Context(), 7, analytics.Period{From: tuesday.AddDays(-59), To: tuesday}, analytics.VitalsFilter{})
	must(t, err)

	equal(t, "period", report.Period, analytics.Period{From: tuesday.AddDays(-29), To: tuesday})
	equal(t, "buckets", report.Buckets, []analytics.SpeedBucket{
		{Above: 0, UpTo: 1500, Visits: 2, Purchased: 1},
		{Above: 1500, UpTo: 2500, Visits: 1, Purchased: 0},
		{Above: 2500, UpTo: 4000, Visits: 1, Purchased: 1},
		{Above: 4000, Visits: 1, Purchased: 1},
	})
	equal(t, "fastest conversion", report.Buckets[0].Conversion(), 0.5)
}
