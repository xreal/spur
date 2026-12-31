package feature_test

import (
	"context"
	"fmt"
	"sync"
	"time"

	"app/analytics"
	"app/analytics/catalog"
	"app/datasets"
	"app/services"
)

// fakeAnalytics answers every read with figures derived from the site it
// was asked about, so a prop shows whose data it carries.
type fakeAnalytics struct {
	services.Analytics
	sites   []uint32
	periods []analytics.Period
	against [][]analytics.Comparison
	filters []analytics.ProductFilter
	devices []analytics.Device
	checks  []analytics.UptimeCheck
	sources []analytics.SourceFilter
	reports []analytics.Breakdown
	pages   []analytics.PageFilter
	goals   []analytics.GoalFilter
	zero    []bool
	gap     analytics.OrderGap
	shift   analytics.ConversionShift
	arrival *analytics.Arrival
	traffic []analytics.Outbound
	failing error

	mu      sync.Mutex
	queries []catalog.Query
	deltas  []datasets.Delta
}

func (f *fakeAnalytics) Pulse(_ context.Context, siteID uint32, currency string, period analytics.Period) (analytics.Pulse, error) {
	f.sites, f.periods = append(f.sites, siteID), append(f.periods, period)
	current := analytics.Totals{Revenue: int64(siteID) * 100, Sales: &analytics.Sales{Net: int64(siteID) * 80, Tax: int64(siteID) * 20}}
	return analytics.Pulse{Period: period, Currency: currency, Current: current}, nil
}

func (f *fakeAnalytics) Overview(_ context.Context, siteID uint32, currency string, period analytics.Period, against []analytics.Comparison) (analytics.Overview, error) {
	f.sites, f.periods, f.against = append(f.sites, siteID), append(f.periods, period), append(f.against, against)
	current := analytics.Totals{Revenue: int64(siteID) * 100, Sales: &analytics.Sales{Net: int64(siteID) * 80, Tax: int64(siteID) * 20}}
	overview := analytics.Overview{Period: period, Currency: currency, Hourly: period.Days() == 1, Current: analytics.Stretch{Totals: current, Stock: analytics.StockViews{Views: 10, Unavailable: uint64(siteID)}}}
	for _, comparison := range against {
		overview.Against = append(overview.Against, analytics.Earlier{Comparison: comparison, Period: period.Against(comparison)})
	}
	return overview, nil
}

func (f *fakeAnalytics) TopProducts(_ context.Context, siteID uint32, _ analytics.Period, against []analytics.Period, _ int) ([]analytics.TopProduct, error) {
	f.sites = append(f.sites, siteID)
	product := analytics.ProductActivity{SKU: fmt.Sprint("SKU-", siteID), Views: 1}
	return []analytics.TopProduct{{ProductActivity: product, Against: make([]analytics.ProductTotals, len(against))}}, nil
}

func (f *fakeAnalytics) Channels(_ context.Context, siteID uint32, currency string, period analytics.Period, against []analytics.Period) (analytics.Channels, error) {
	f.sites, f.reports = append(f.sites, siteID), append(f.reports, analytics.ByChannel)
	row := analytics.TopChannel{Source: analytics.Source{Key: fmt.Sprint("channels-", siteID)}, Against: make([]analytics.ChannelBefore, len(against))}
	return analytics.Channels{Period: period, Currency: currency, Rows: []analytics.TopChannel{row}}, nil
}

func (f *fakeAnalytics) Products(_ context.Context, siteID uint32, _ analytics.Period, filter analytics.ProductFilter) (analytics.ProductPage, error) {
	f.sites, f.filters = append(f.sites, siteID), append(f.filters, filter)
	products := []analytics.ProductActivity{{SKU: fmt.Sprint("SKU-", siteID), Views: 1}}
	return analytics.ProductPage{Filter: filter, Products: products, Matches: 1}, nil
}

func (f *fakeAnalytics) ProductDetail(_ context.Context, siteID uint32, period analytics.Period, sku string) (analytics.ProductDetail, error) {
	f.sites = append(f.sites, siteID)
	return analytics.ProductDetail{SKU: sku, Period: period, Current: analytics.ProductTotals{Views: uint64(siteID)}}, nil
}

func (f *fakeAnalytics) Stock(_ context.Context, siteID uint32, period analytics.Period) (analytics.Stock, error) {
	f.sites = append(f.sites, siteID)
	return analytics.Stock{Period: period, Current: analytics.StockViews{Views: 10, Unavailable: uint64(siteID)}}, nil
}

func (f *fakeAnalytics) ZeroResultSearches(_ context.Context, siteID uint32, _ analytics.Period, _ int) ([]analytics.ZeroResultSearch, error) {
	f.sites = append(f.sites, siteID)
	return []analytics.ZeroResultSearch{{Query: fmt.Sprint("query-", siteID), Searches: 2}}, nil
}

func (f *fakeAnalytics) RecordUptimeChecks(_ context.Context, _ string, checks []analytics.UptimeCheck) error {
	f.checks = append(f.checks, checks...)
	return nil
}

func (f *fakeAnalytics) VitalsSummary(_ context.Context, siteID uint32, period analytics.Period, filter analytics.VitalsFilter) (analytics.VitalsSummary, error) {
	f.sites, f.devices = append(f.sites, siteID), append(f.devices, filter.Device)
	current := analytics.Vitals{LCP: analytics.Reading{P75: float64(siteID) * 1000, Good: uint64(siteID), Rating: analytics.RatedGood}}
	return analytics.VitalsSummary{Period: period, Filter: filter, Current: current}, nil
}

func (f *fakeAnalytics) SlowestPages(_ context.Context, siteID uint32, _ analytics.Period, filter analytics.VitalsFilter, _ uint64, _ int) ([]analytics.PageVitals, error) {
	f.sites, f.devices = append(f.sites, siteID), append(f.devices, filter.Device)
	return []analytics.PageVitals{{Path: fmt.Sprint("/site-", siteID), Loads: 100, LCP: 3000}}, nil
}

func (f *fakeAnalytics) SpeedConversion(_ context.Context, siteID uint32, period analytics.Period, filter analytics.VitalsFilter) (analytics.SpeedConversion, error) {
	f.sites, f.devices = append(f.sites, siteID), append(f.devices, filter.Device)
	return analytics.SpeedConversion{Period: period, Filter: filter, Buckets: []analytics.SpeedBucket{{UpTo: 1500, Visits: uint64(siteID)}}}, nil
}

func (f *fakeAnalytics) UptimeHistory(_ context.Context, siteID uint32, days analytics.Period) ([]analytics.MonitorUptime, error) {
	f.sites, f.periods = append(f.sites, siteID), append(f.periods, days)
	return []analytics.MonitorUptime{{MonitorID: siteID, Quarter: analytics.Availability{Checks: 100, Failed: 1}}}, nil
}

func (f *fakeAnalytics) UptimeLatency(_ context.Context, siteID uint32, period analytics.Period) (analytics.UptimeLatency, error) {
	f.sites = append(f.sites, siteID)
	return analytics.UptimeLatency{Period: period, Monitors: []analytics.MonitorLatency{{MonitorID: siteID}}}, nil
}

func (f *fakeAnalytics) Tracking(_ context.Context, siteID uint32, period analytics.Period) (analytics.Tracking, error) {
	f.sites = append(f.sites, siteID)
	return analytics.Tracking{Period: period, Visitors: uint64(siteID) * 10, ConsentedVisitors: uint64(siteID)}, nil
}

func (f *fakeAnalytics) LastArrival(_ context.Context, siteID uint32, _ time.Time) (*analytics.Arrival, error) {
	f.sites = append(f.sites, siteID)
	return f.arrival, f.failing
}

func (f *fakeAnalytics) OrderGap(_ context.Context, siteID uint32, _ time.Time, _ int) (analytics.OrderGap, error) {
	f.sites = append(f.sites, siteID)
	return f.gap, f.failing
}

func (f *fakeAnalytics) ConversionShift(_ context.Context, siteID uint32, _ time.Time) (analytics.ConversionShift, error) {
	f.sites = append(f.sites, siteID)
	return f.shift, f.failing
}

func (f *fakeAnalytics) Searches(_ context.Context, siteID uint32, period analytics.Period, zeroOnly bool, _ int) (analytics.Searches, error) {
	f.sites, f.zero = append(f.sites, siteID), append(f.zero, zeroOnly)
	terms := []analytics.SearchTerm{{Query: fmt.Sprint("query-", siteID), Searches: 2}}
	return analytics.Searches{Period: period, ZeroOnly: zeroOnly, Terms: terms}, nil
}

func (f *fakeAnalytics) Sources(_ context.Context, siteID uint32, currency string, period analytics.Period, by analytics.Breakdown, filter analytics.SourceFilter, _ int) (analytics.Sources, error) {
	f.sites, f.reports, f.sources = append(f.sites, siteID), append(f.reports, by), append(f.sources, filter)
	rows := []analytics.Source{{Key: fmt.Sprint(by, "-", siteID), Visits: analytics.Visits{Count: uint64(siteID)}}}
	return analytics.Sources{Period: period, Filter: filter, By: by, Currency: currency, Rows: rows}, nil
}

func (f *fakeAnalytics) ChannelRevenue(_ context.Context, siteID uint32, currency string, period analytics.Period, filter analytics.SourceFilter) (analytics.ChannelRevenue, error) {
	f.sites, f.sources = append(f.sites, siteID), append(f.sources, filter)
	channels := []analytics.ChannelSeries{{Key: "direct", Total: int64(siteID) * 100}}
	return analytics.ChannelRevenue{Period: period, Filter: filter, Currency: currency, Channels: channels}, nil
}

func (f *fakeAnalytics) Pages(_ context.Context, siteID uint32, period analytics.Period, filter analytics.PageFilter, _ int) (analytics.Pages, error) {
	f.sites, f.pages = append(f.sites, siteID), append(f.pages, filter)
	return analytics.Pages{Period: period, Filter: filter, Pages: []analytics.Page{{Path: fmt.Sprint("/site-", siteID), Views: 1}}}, nil
}

func (f *fakeAnalytics) Exits(_ context.Context, siteID uint32, period analytics.Period, filter analytics.PageFilter, _ int) (analytics.Exits, error) {
	f.sites, f.pages = append(f.sites, siteID), append(f.pages, filter)
	return analytics.Exits{Period: period, Filter: filter, Exits: []analytics.Exit{{Domain: fmt.Sprint("site-", siteID, ".example"), Clicks: 1}}}, nil
}

func (f *fakeAnalytics) Goals(_ context.Context, siteID uint32, period analytics.Period, filter analytics.GoalFilter, _ int) (analytics.Goals, error) {
	f.sites, f.goals = append(f.sites, siteID), append(f.goals, filter)
	goals := []analytics.Goal{{Key: fmt.Sprint("goal_", siteID), Events: 1}}
	return analytics.Goals{Period: period, Filter: filter, Visits: 10, Goals: goals, Sources: []analytics.Goal{}, Pages: []analytics.Goal{}}, nil
}

func (f *fakeAnalytics) Customers(_ context.Context, siteID uint32, currency string, period analytics.Period) (analytics.Customers, error) {
	f.sites, f.periods = append(f.sites, siteID), append(f.periods, period)
	current := analytics.BuyerMix{Returning: analytics.BuyerFigures{Orders: int64(siteID), Revenue: int64(siteID) * 100}}
	return analytics.Customers{Period: period, Currency: currency, Current: current}, nil
}

func (f *fakeAnalytics) Cohorts(_ context.Context, siteID uint32, period analytics.Period) (analytics.Cohorts, error) {
	f.sites = append(f.sites, siteID)
	return analytics.Cohorts{Period: period, Months: []analytics.Cohort{{Buyers: uint64(siteID), Returned: []uint64{1}}}}, nil
}

func (f *fakeAnalytics) OrderValues(_ context.Context, siteID uint32, currency string, period analytics.Period) (analytics.OrderValues, error) {
	f.sites = append(f.sites, siteID)
	return analytics.OrderValues{Period: period, Currency: currency, Orders: uint64(siteID), Bands: []analytics.ValueBand{}}, nil
}

func (f *fakeAnalytics) Journeys(_ context.Context, siteID uint32, period analytics.Period) (analytics.Journeys, error) {
	f.sites = append(f.sites, siteID)
	return analytics.Journeys{Period: period, Buyers: uint64(siteID)}, nil
}

// Metric answers each query with one row keyed by its event and valued by
// the site, in the unit the query carries.
func (f *fakeAnalytics) Metric(_ context.Context, siteID uint32, _ string, period analytics.Period, query catalog.Query) (analytics.Series, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sites, f.queries = append(f.sites, siteID), append(f.queries, query)
	return analytics.Series{Period: period, Metric: query.Metric, Unit: query.Unit, Rows: []catalog.Row{{Key: query.Event, Value: float64(siteID)}}}, nil
}

func (f *fakeAnalytics) CustomEvents(_ context.Context, siteID uint32, _ analytics.Period) ([]analytics.CustomEvent, error) {
	f.sites = append(f.sites, siteID)
	return []analytics.CustomEvent{{Name: fmt.Sprint("signup_", siteID), Props: []string{"source"}}}, nil
}

func (f *fakeAnalytics) RecordDatasetDeltas(_ context.Context, _ string, deltas []datasets.Delta) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing != nil {
		return f.failing
	}
	f.deltas = append(f.deltas, deltas...)
	return nil
}

func (f *fakeAnalytics) CostCoverage(_ context.Context, siteID uint32, period analytics.Period, _ int) (analytics.CostCoverage, error) {
	f.sites, f.periods = append(f.sites, siteID), append(f.periods, period)
	return analytics.CostCoverage{Period: period, Units: int64(siteID), Uncosted: []analytics.UncostedSKU{}}, nil
}

func (f *fakeAnalytics) ServerUsage(_ context.Context, siteID, serverID uint32, span analytics.ServerSpan, _ time.Time) (analytics.ServerUsage, error) {
	f.sites = append(f.sites, siteID)
	return analytics.ServerUsage{ServerID: serverID, Span: span}, nil
}

func (f *fakeAnalytics) Outbound(_ context.Context, siteID uint32, _ time.Time) ([]analytics.Outbound, error) {
	f.sites = append(f.sites, siteID)
	return f.traffic, nil
}
