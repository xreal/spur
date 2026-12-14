package analytics_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"app/analytics"
	"app/pkg/events"
)

// visitor is who the ingest says a request came from.
type visitor struct {
	country, region, city, language        string
	device                                 events.Device
	os, osVersion, browser, browserVersion string
}

var (
	munichIPhone  = visitor{"DE", "Bavaria", "Munich", "de-DE", events.Mobile, "iOS", "17", "Safari", "17"}
	berlinMac     = visitor{"DE", "Berlin", "Berlin", "de-DE", events.Desktop, "macOS", "", "Chrome", "131"}
	viennaAndroid = visitor{"AT", "Vienna", "Vienna", "de-AT", events.Mobile, "Android", "14", "Chrome", "131"}
)

// stop is one event of a visitor's visit and, for Live, what it showed.
type stop struct {
	site        uint32
	session     uint64
	at          time.Time
	visit       time.Time
	name        string
	firsts      events.Firsts
	cart        string
	who         visitor
	path, sku   string
	acquisition string
}

// visitFrom tracks one visit that begins at start: it lands, sees more
// pages and buys the cart, if it was given one.
func visitFrom(site uint32, session uint64, start time.Time, who visitor, pages int, cart string) []stop {
	at := func(n int) time.Time { return start.Add(time.Duration(n) * time.Second) }
	stops := []stop{{site: site, session: session, at: at(0), visit: start, name: "page_view", firsts: landed, who: who}}
	if pages > 1 {
		stops = append(stops, stop{site: site, session: session, at: at(1), visit: start, name: "page_view", firsts: events.SecondPageView, who: who})
	}
	if cart != "" {
		stops = append(stops,
			stop{site: site, session: session, at: at(2), visit: start, name: "add_to_cart", firsts: events.FirstAddToCart, cart: cart, who: who},
			stop{site: site, session: session, at: at(3), visit: start, name: "purchase", firsts: events.FirstPurchase, cart: cart, who: who},
		)
	}

	return stops
}

func at10(day time.Time, session uint64) time.Time {
	return day.Add(10*time.Hour + time.Duration(session)*time.Minute)
}

// arrive inserts stops as one ingest batch; a batch sent again with its
// token is the retry of a lost acknowledgement.
func arrive(t *testing.T, conn driver.Conn, token string, stops ...stop) {
	t.Helper()
	ctx := t.Context()
	if token != "" {
		ctx = clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{"insert_deduplication_token": token}))
	}
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO events (
		site_id, timestamp, event_name, session_id, visit_start, visit_firsts, cart_key, path, sku, acquisition,
		country, region, city, language, device, os, os_version, browser, browser_version)`)
	must(t, err)
	for _, s := range stops {
		visit := s.visit
		if visit.IsZero() {
			visit = time.Unix(0, 0)
		}
		must(t, batch.Append(s.site, s.at, s.name, s.session, visit, uint16(s.firsts), s.cart, s.path, s.sku, s.acquisition,
			s.who.country, s.who.region, s.who.city, s.who.language, int8(s.who.device),
			s.who.os, s.who.osVersion, s.who.browser, s.who.browserVersion))
	}
	must(t, batch.Send())
}

func TestSegmentsCountVisitsAndTheMoneyTheirCartsBrought(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	mon, tue := monday.In(time.UTC), tuesday.In(time.UTC)
	var stops []stop
	for _, visit := range [][]stop{
		visitFrom(7, 1, at10(mon, 1), munichIPhone, 2, "K1"),
		visitFrom(7, 2, at10(mon, 2), berlinMac, 1, ""),
		visitFrom(7, 3, at10(tue, 3), viennaAndroid, 2, "K2"),
		visitFrom(7, 4, at10(tue, 4), munichIPhone, 1, ""),
		visitFrom(8, 5, at10(mon, 5), munichIPhone, 1, "K9"),
	} {
		stops = append(stops, visit...)
	}
	arrive(t, conn, "", stops...)
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{
		order(7, "K1", monday, 5000),
		order(7, "K2", tuesday, 3000),
		order(7, "phone", tuesday, 900),
		order(8, "K9", monday, 7777),
	}))
	must(t, clickhouse.RecordLedger(ctx, "refunds", []events.OrderLedgerEntry{refund("K1", tuesday, 1000)}))

	read := func(by analytics.Dimension, filter analytics.AudienceFilter) analytics.Segments {
		t.Helper()
		segments, err := clickhouse.Segments(ctx, 7, "EUR", week, by, filter, 10)
		must(t, err)
		return segments
	}
	all := analytics.AudienceFilter{}

	countries := read(analytics.ByCountry, all)
	equal(t, "countries", countries.Rows, []analytics.Segment{
		{Key: "DE", Visits: analytics.Visits{Count: 3, Landed: 3, Bounced: 2, PageViews: 4, Carted: 1, Purchased: 1}, Orders: 1, Revenue: 4000},
		{Key: "AT", Visits: analytics.Visits{Count: 1, Landed: 1, PageViews: 2, Carted: 1, Purchased: 1}, Orders: 1, Revenue: 3000},
	})
	equal(t, "every visit", countries.Total, analytics.Visits{Count: 4, Landed: 4, Bounced: 2, PageViews: 6, Carted: 2, Purchased: 2})
	equal(t, "measure", countries.NetSales, false)

	equal(t, "regions of Germany", read(analytics.ByRegion, analytics.AudienceFilter{Country: "DE"}).Rows, []analytics.Segment{
		{Key: "Bavaria", Visits: analytics.Visits{Count: 2, Landed: 2, Bounced: 1, PageViews: 3, Carted: 1, Purchased: 1}, Orders: 1, Revenue: 4000},
		{Key: "Berlin", Visits: analytics.Visits{Count: 1, Landed: 1, Bounced: 1, PageViews: 1}},
	})
	equal(t, "cities of Bavaria", read(analytics.ByCity, analytics.AudienceFilter{Country: "DE", Region: "Bavaria"}).Rows, []analytics.Segment{
		{Key: "Munich", Visits: analytics.Visits{Count: 2, Landed: 2, Bounced: 1, PageViews: 3, Carted: 1, Purchased: 1}, Orders: 1, Revenue: 4000},
	})
	equal(t, "languages", keys(read(analytics.ByLanguage, all)), []string{"de-DE", "de-AT"})

	equal(t, "devices", read(analytics.ByDevice, all).Rows, []analytics.Segment{
		{Key: "mobile", Visits: analytics.Visits{Count: 3, Landed: 3, Bounced: 1, PageViews: 5, Carted: 2, Purchased: 2}, Orders: 2, Revenue: 7000},
		{Key: "desktop", Visits: analytics.Visits{Count: 1, Landed: 1, Bounced: 1, PageViews: 1}},
	})
	equal(t, "systems", keys(read(analytics.ByOS, all)), []string{"iOS", "Android", "macOS"})
	equal(t, "versions of iOS", keys(read(analytics.ByOSVersion, analytics.AudienceFilter{OS: "iOS"})), []string{"17"})
	// As many visits on either, Safari's carts brought more money.
	equal(t, "browsers", keys(read(analytics.ByBrowser, all)), []string{"Safari", "Chrome"})
	equal(t, "versions of Chrome", keys(read(analytics.ByBrowserVersion, analytics.AudienceFilter{Browser: "Chrome"})), []string{"131"})
}

func TestSegmentsNarrowOnlyByWhatTheirRollupHolds(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	mon := monday.In(time.UTC)
	arrive(t, conn, "", append(append(
		visitFrom(7, 1, at10(mon, 1), munichIPhone, 1, "K1"),
		visitFrom(7, 2, at10(mon, 2), berlinMac, 1, "K2")...),
		visitFrom(7, 3, at10(mon, 3), viennaAndroid, 1, "")...)...)
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{order(7, "K1", monday, 5000), order(7, "K2", monday, 2000)}))

	phones := analytics.AudienceFilter{Country: "DE", Device: analytics.Mobile, OS: "iOS"}
	read := func(by analytics.Dimension) analytics.Segments {
		t.Helper()
		segments, err := clickhouse.Segments(ctx, 7, "EUR", week, by, phones, 10)
		must(t, err)
		return segments
	}

	languages := read(analytics.ByLanguage)
	equal(t, "languages of German phones", languages.Rows, []analytics.Segment{
		{Key: "de-DE", Visits: analytics.Visits{Count: 1, Landed: 1, Bounced: 1, PageViews: 1, Carted: 1, Purchased: 1}, Orders: 1, Revenue: 5000},
	})
	equal(t, "geography knows no system", languages.Filter, analytics.AudienceFilter{Country: "DE", Device: analytics.Mobile})
	equal(t, "what geography narrows", languages.Narrows, []string{"country", "language", "device"})

	regions := read(analytics.ByRegion)
	equal(t, "places know no device", regions.Filter, analytics.AudienceFilter{Country: "DE"})
	equal(t, "regions of Germany on any device", keys(regions), []string{"Bavaria", "Berlin"})

	browsers := read(analytics.ByBrowser)
	equal(t, "technology knows no country", browsers.Filter, analytics.AudienceFilter{Device: analytics.Mobile, OS: "iOS"})
	equal(t, "browsers of iPhones anywhere", keys(browsers), []string{"Safari"})
	equal(t, "visits of iPhones", browsers.Total.Count, uint64(1))
}

func TestSegmentsGroupVisitsAndMoneyIntoTheSitesDays(t *testing.T) {
	clickhouse, conn := open(t)
	berlin := zone(t, "Europe/Berlin")
	// 23:30 UTC on Sunday is Monday in Berlin; 23:30 UTC on Tuesday is already Wednesday there.
	sunday := monday.In(time.UTC).Add(-30 * time.Minute)
	tuesdayNight := tuesday.In(time.UTC).Add(23*time.Hour + 30*time.Minute)
	arrive(t, conn, "", append(visitFrom(7, 1, sunday, munichIPhone, 1, "K1"), visitFrom(7, 2, tuesdayNight, berlinMac, 1, "K2")...)...)
	late := func(entry events.OrderLedgerEntry, at time.Time) events.OrderLedgerEntry {
		entry.OccurredAt = at.Add(time.Minute)
		return entry
	}
	must(t, clickhouse.RecordLedger(t.Context(), "orders", []events.OrderLedgerEntry{
		late(order(7, "K1", monday, 5000), sunday),
		late(order(7, "K2", tuesday, 2000), tuesdayNight),
	}))

	period := week.AsOf(time.Date(2026, time.November, 10, 12, 0, 0, 0, berlin))
	devices, err := clickhouse.Segments(t.Context(), 7, "EUR", period, analytics.ByDevice, analytics.AudienceFilter{}, 10)
	must(t, err)

	equal(t, "Berlin's Monday and Tuesday", devices.Rows, []analytics.Segment{
		{Key: "mobile", Visits: analytics.Visits{Count: 1, Landed: 1, Bounced: 1, PageViews: 1, Carted: 1, Purchased: 1}, Orders: 1, Revenue: 5000},
	})
}

func TestSegmentsCountARetriedBatchOnce(t *testing.T) {
	clickhouse, conn := open(t)
	ctx := t.Context()
	batch := visitFrom(7, 1, at10(monday.In(time.UTC), 1), munichIPhone, 2, "K1")
	arrive(t, conn, "batch-1", batch...)
	arrive(t, conn, "batch-1", batch...)
	sold := order(7, "K1", monday, 5950)
	if !sold.Itemize(events.Sales{Gross: 5000, Tax: 950}) {
		t.Fatal("sales don't add up")
	}
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{sold}))
	must(t, clickhouse.RecordLedger(ctx, "orders", []events.OrderLedgerEntry{sold}))

	cities, err := clickhouse.Segments(ctx, 7, "EUR", week, analytics.ByCity, analytics.AudienceFilter{Country: "DE", Region: "Bavaria"}, 10)
	must(t, err)

	equal(t, "net sales", cities.NetSales, true)
	equal(t, "Munich once", cities.Rows, []analytics.Segment{
		{Key: "Munich", Visits: analytics.Visits{Count: 1, Landed: 1, PageViews: 2, Carted: 1, Purchased: 1}, Orders: 1, Revenue: 5000},
	})
}

func TestAudienceFiltersKeepOnlyWhatTheIngestCouldHaveStored(t *testing.T) {
	for _, c := range []struct {
		filter, want analytics.AudienceFilter
	}{
		{analytics.AudienceFilter{Country: "DE", Region: "Bavaria", Language: "de-DE", Device: analytics.Tablet, OS: "iPadOS", Browser: "Safari"},
			analytics.AudienceFilter{Country: "DE", Region: "Bavaria", Language: "de-DE", Device: analytics.Tablet, OS: "iPadOS", Browser: "Safari"}},
		{analytics.AudienceFilter{Country: "de", Region: "Bavaria"}, analytics.AudienceFilter{}},
		{analytics.AudienceFilter{Country: "DEU"}, analytics.AudienceFilter{}},
		{analytics.AudienceFilter{Device: "toaster", Browser: strings.Repeat("x", 65)}, analytics.AudienceFilter{}},
	} {
		equal(t, "filter", c.filter.Normalized(), c.want)
	}
}

func keys(segments analytics.Segments) []string {
	keys := []string{}
	for _, row := range segments.Rows {
		keys = append(keys, row.Key)
	}

	return keys
}
