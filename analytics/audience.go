package analytics

import (
	"context"
	"slices"
)

// Dimension names what an audience report groups visits by.
type Dimension string

const (
	ByCountry        Dimension = "countries"
	ByRegion         Dimension = "regions"
	ByCity           Dimension = "cities"
	ByLanguage       Dimension = "languages"
	ByDevice         Dimension = "devices"
	ByOS             Dimension = "systems"
	ByOSVersion      Dimension = "system_versions"
	ByBrowser        Dimension = "browsers"
	ByBrowserVersion Dimension = "browser_versions"
)

// Filters an audience report can be narrowed by, named as the links name them.
const (
	narrowsCountry  = "country"
	narrowsRegion   = "region"
	narrowsLanguage = "language"
	narrowsDevice   = "device"
	narrowsOS       = "os"
	narrowsBrowser  = "browser"
)

// dimension is what a report reads: the rollup that holds its key and the
// filters that rollup can honour. Its key names a column that the rollup
// and a cart's audience share, so visits and money group alike. Rows
// without a key count nowhere, like a visit whose country GeoIP missed.
type dimension struct {
	table, key string
	narrows    []string
}

var (
	geography = []string{narrowsCountry, narrowsLanguage, narrowsDevice}
	place     = []string{narrowsCountry, narrowsRegion}
	tech      = []string{narrowsDevice, narrowsOS, narrowsBrowser}
)

var dimensions = map[Dimension]dimension{
	ByCountry:        {table: "geo_hourly", key: "country", narrows: geography},
	ByLanguage:       {table: "geo_hourly", key: "language", narrows: geography},
	ByRegion:         {table: "city_hourly", key: "region", narrows: place},
	ByCity:           {table: "city_hourly", key: "city", narrows: place},
	ByDevice:         {table: "tech_hourly", key: "if(device = 'unknown', '', toString(device))", narrows: tech},
	ByOS:             {table: "tech_hourly", key: "os", narrows: tech},
	ByOSVersion:      {table: "tech_hourly", key: "os_version", narrows: tech},
	ByBrowser:        {table: "tech_hourly", key: "browser", narrows: tech},
	ByBrowserVersion: {table: "tech_hourly", key: "browser_version", narrows: tech},
}

// AudienceFilter narrows audience reports to one place, language, kind of
// device, operating system or browser. The zero value keeps them all.
type AudienceFilter struct {
	Country  string `json:"country"`
	Region   string `json:"region"`
	Language string `json:"language"`
	Device   Device `json:"device"`
	OS       string `json:"os"`
	Browser  string `json:"browser"`
}

// maxKey bounds a filter value; the ingest stores none longer.
const maxKey = 64

// Normalized drops what no audience is ever narrowed by: a country that is
// no ISO code, an unknown device, an overlong value, and a region without
// its country, since regions of different countries share names.
func (f AudienceFilter) Normalized() AudienceFilter {
	if !isCountryCode(f.Country) {
		f.Country = ""
	}
	if f.Country == "" || len(f.Region) > maxKey {
		f.Region = ""
	}
	if len(f.Language) > maxKey {
		f.Language = ""
	}
	if len(f.OS) > maxKey {
		f.OS = ""
	}
	if len(f.Browser) > maxKey {
		f.Browser = ""
	}
	f.Device = VitalsFilter{Device: f.Device}.Normalized().Device

	return f
}

// isCountryCode accepts what GeoIP and the edge write: ISO 3166 alpha-2.
func isCountryCode(s string) bool {
	return len(s) == 2 && 'A' <= s[0] && s[0] <= 'Z' && 'A' <= s[1] && s[1] <= 'Z'
}

// within keeps the filters the named ones allow and drops the rest.
func (f AudienceFilter) within(narrows []string) AudienceFilter {
	kept := AudienceFilter{}
	for _, name := range narrows {
		switch name {
		case narrowsCountry:
			kept.Country = f.Country
		case narrowsRegion:
			kept.Region = f.Region
		case narrowsLanguage:
			kept.Language = f.Language
		case narrowsDevice:
			kept.Device = f.Device
		case narrowsOS:
			kept.OS = f.OS
		case narrowsBrowser:
			kept.Browser = f.Browser
		}
	}

	return kept
}

func (f AudienceFilter) where() (string, []any) {
	sql, args := "", []any{}
	for _, narrow := range []struct{ column, value string }{
		{"country", f.Country},
		{"region", f.Region},
		{"language", f.Language},
		{"device", string(f.Device)},
		{"os", f.OS},
		{"browser", f.Browser},
	} {
		if narrow.value != "" {
			sql, args = sql+" AND "+narrow.column+" = ?", append(args, narrow.value)
		}
	}

	return sql, args
}

// Segment is one row of an audience report: the visits that began in the
// period from its place, language, device, system or browser, and the
// orders of carts bought that way with the money they moved in the period.
type Segment struct {
	Key     string `json:"key"`
	Visits  Visits `json:"visits"`
	Orders  int64  `json:"orders"`
	Revenue int64  `json:"revenue"`
}

// Segments is one audience report of a period. Filter is what it was
// narrowed by and Narrows the filters its rollup can honour at all, so a
// screen can say which of its filters a report leaves out. Total counts
// every visit under the filter, those without a key too: it is the
// average each row is measured against. Revenue is net sales once every
// ledger entry of the period splits its money, as on the pulse.
type Segments struct {
	Period   Period         `json:"period"`
	Filter   AudienceFilter `json:"filter"`
	Narrows  []string       `json:"narrows"`
	By       Dimension      `json:"by"`
	Currency string         `json:"currency"`
	NetSales bool           `json:"netSales"`
	Total    Visits         `json:"total"`
	Rows     []Segment      `json:"rows"`
}

// Segments ranks a site's visits by what by groups them into, most visits
// first, at most limit. The money comes only from the order ledger, in the
// given currency, joined to each order's cart.
func (c *ClickHouse) Segments(ctx context.Context, siteID uint32, currency string, period Period, by Dimension, filter AudienceFilter, limit int) (Segments, error) {
	report, ok := dimensions[by]
	if !ok {
		by, report = ByCountry, dimensions[ByCountry]
	}
	filter = filter.Normalized().within(report.narrows)
	segments := Segments{Period: period, Filter: filter, Narrows: report.narrows, By: by, Currency: currency, Rows: []Segment{}}

	narrow, narrowArgs := filter.where()
	visits := `
		sum(visits) AS count, sum(paged_visits) AS landed, toUInt64(sum(paged_visits) - sum(multi_page_visits)) AS bounced,
		sum(pageviews) AS page_views, sum(engaged_ms) AS engaged_ms, sum(product_visits) AS viewed,
		sum(cart_visits) AS carted, sum(checkout_visits) AS checked_out, sum(purchase_visits) AS purchased
		FROM ` + report.table + `
		WHERE site_id = ? AND hour >= ? AND hour < ?` + narrow
	visitArgs := slices.Concat([]any{siteID, period.start(), period.end()}, narrowArgs)
	entries, entriesArgs := audienceEntries.query(siteID, currency, period)

	var (
		netSales bool
		rows     []struct {
			IsTotal uint8  `ch:"is_total"`
			Key     string `ch:"key"`
			Visits
			Orders  int64 `ch:"orders"`
			Revenue int64 `ch:"revenue"`
			Net     int64 `ch:"net"`
		}
	)
	err := parallel(ctx,
		func(ctx context.Context) error {
			var err error
			netSales, err = c.periodNetSales(ctx, siteID, currency, period)
			return err
		},
		func(ctx context.Context) error {
			return c.conn.Select(ctx, &rows, `
				SELECT is_total, key,
					count, landed, bounced, page_views, engaged_ms, viewed, carted, checked_out, purchased,
					orders, revenue, net
				FROM (
					SELECT toUInt8(grouping(key)) AS is_total, `+report.key+` AS key, `+visits+`
					GROUP BY GROUPING SETS ((key), ())
					HAVING is_total = 1 OR key != ''
				) AS visited
				FULL OUTER JOIN (
					SELECT toUInt8(0) AS is_total, `+report.key+` AS key,
						toInt64(countIf(kind = 'order')) AS orders, sum(gross_cents) + sum(refund_cents) AS revenue, sum(net_cents) AS net
					FROM (`+entries+`)
					WHERE tracked`+narrow+`
					GROUP BY key
					HAVING key != ''
				) AS bought USING (is_total, key)
				ORDER BY is_total DESC, count DESC, revenue DESC, key
				LIMIT ?`, slices.Concat(visitArgs, entriesArgs, narrowArgs, []any{limit + 1})...)
		},
	)
	if err != nil {
		return segments, err
	}

	segments.NetSales = netSales
	for _, row := range rows {
		if row.IsTotal == 1 {
			segments.Total = row.Visits
			continue
		}
		segments.Rows = append(segments.Rows, Segment{
			Key: row.Key, Visits: row.Visits, Orders: row.Orders, Revenue: chooseMoney(netSales, row.Revenue, row.Net),
		})
	}
	if len(segments.Rows) > limit {
		segments.Rows = segments.Rows[:limit]
	}

	return segments, nil
}

// audienceEntries carry the audience of each order's cart, under the
// columns the audience rollups use.
var audienceEntries = cartJoin{
	rollup: "cart_state",
	merged: "argMaxMerge(audience) AS audience",
	columns: `c.audience.country AS country, c.audience.region AS region, c.audience.city AS city,
		c.audience.language AS language, c.audience.device AS device,
		c.audience.os AS os, c.audience.os_version AS os_version,
		c.audience.browser AS browser, c.audience.browser_version AS browser_version`,
}
