package analytics

import (
	"cmp"
	"context"
	"slices"
	"time"

	"go.laravel.com/date"

	"app/pkg/events"
)

// Breakdown names what a source report groups visits by.
type Breakdown string

const (
	ByChannel  Breakdown = "channels"
	ByReferrer Breakdown = "referrers"
	ByCampaign Breakdown = "campaigns"
	ByLanding  Breakdown = "landings"
)

// breakdown is what a report reads. Its expressions name columns that the
// visit rollup and a cart's touch share, so visits and money group alike.
// Rows without a key count nowhere: a visit without a referrer is no
// referrer's, one without tags no campaign's. A campaign is keyed by its
// name, source and medium; a click id stands in for a source nobody
// tagged. Nothing a request sends reaches the SQL.
type breakdown struct {
	table, landed       string
	key, source, medium string
	tagged              string
}

var breakdowns = map[Breakdown]breakdown{
	ByChannel:  {table: "acquisition_hourly", landed: "paged_visits", key: "acquisition", source: "''", medium: "''", tagged: "key != ''"},
	ByReferrer: {table: "acquisition_hourly", landed: "paged_visits", key: "referrer_domain", source: "''", medium: "''", tagged: "key != ''"},
	ByCampaign: {
		table: "acquisition_hourly", landed: "paged_visits",
		key: "utm_campaign", source: "if(utm_source != '', utm_source, click_id)", medium: "utm_medium",
		tagged: "key != '' OR source != ''",
	},
	// A visit lands with its first page view; landing_hourly counts only those.
	ByLanding: {table: "landing_hourly", landed: "visits", key: "landing_path", source: "''", medium: "''", tagged: "key != ''"},
}

// SourceFilter narrows source reports to one channel group, one kind of
// device or, for landing pages only, the pages below a path. The zero
// value keeps them all.
type SourceFilter struct {
	Acquisition events.Acquisition `json:"acquisition"`
	Device      Device             `json:"device"`
	Landing     string             `json:"landing"`
}

// Normalized drops what the rollups cannot narrow by: an unknown channel
// group or device, and a path for any report but landing pages.
func (f SourceFilter) Normalized(by Breakdown) SourceFilter {
	if !f.Acquisition.Known() {
		f.Acquisition = ""
	}
	f.Device = VitalsFilter{Device: f.Device}.Normalized().Device
	if by != ByLanding {
		f.Landing = ""
	}

	return f
}

func (f SourceFilter) where() (string, []any) {
	sql, args := "", []any{}
	if f.Acquisition != "" {
		sql, args = sql+" AND acquisition = ?", append(args, string(f.Acquisition))
	}
	if f.Device != AnyDevice {
		sql, args = sql+" AND device = ?", append(args, string(f.Device))
	}
	if f.Landing != "" {
		sql, args = sql+" AND startsWith(landing_path, ?)", append(args, f.Landing)
	}

	return sql, args
}

// Source is one row of a breakdown: the visits that began in the period
// with its channel group, referrer, campaign or landing page, and the
// orders of carts that arrived that way with the money they moved in the
// period. Campaigns name the source and medium they were tagged with.
type Source struct {
	Key     string `json:"key"`
	Source  string `json:"source,omitempty"`
	Medium  string `json:"medium,omitempty"`
	Visits  Visits `json:"visits"`
	Orders  int64  `json:"orders"`
	Revenue int64  `json:"revenue"`
}

// Untracked is the money of orders whose cart no tracked visit carried:
// placed by phone, in an app or from a browser that blocked spur.js.
type Untracked struct {
	Orders  int64 `json:"orders"`
	Revenue int64 `json:"revenue"`
}

// Sources is one breakdown of a period, named by the filter it applied.
// Revenue is net sales once every ledger entry of the period splits its
// money, as on the pulse; until then it is what buyers paid less what went
// back. Untracked stays zero under a filter: nobody knows where those
// orders came from.
type Sources struct {
	Period    Period       `json:"period"`
	Filter    SourceFilter `json:"filter"`
	By        Breakdown    `json:"by"`
	Currency  string       `json:"currency"`
	NetSales  bool         `json:"netSales"`
	Rows      []Source     `json:"rows"`
	Untracked Untracked    `json:"untracked"`
}

// Sources ranks a site's visits by what by groups them into, most visits
// first, at most limit. The money comes only from the order ledger, in the
// given currency, joined to each order's cart.
func (c *ClickHouse) Sources(ctx context.Context, siteID uint32, currency string, period Period, by Breakdown, filter SourceFilter, limit int) (Sources, error) {
	report, ok := breakdowns[by]
	if !ok {
		by, report = ByChannel, breakdowns[ByChannel]
	}
	filter = filter.Normalized(by)
	sources := Sources{Period: period, Filter: filter, By: by, Currency: currency, Rows: []Source{}}

	narrow, narrowArgs := filter.where()
	entries, entriesArgs := touchEntries.query(siteID, currency, period)
	unfiltered := filter == (SourceFilter{})
	boughtWhere, fetchLimit := "tracked", limit
	if unfiltered {
		boughtWhere, fetchLimit = "1", limit+1
	}
	args := slices.Concat([]any{siteID, period.start(), period.end()}, narrowArgs, entriesArgs, narrowArgs, []any{fetchLimit})

	var (
		netSales bool
		rows     []struct {
			Tracked bool   `ch:"tracked"`
			Key     string `ch:"key"`
			Source  string `ch:"source"`
			Medium  string `ch:"medium"`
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
				SELECT tracked, key, source, medium,
					count, landed, bounced, page_views, engaged_ms, viewed, carted, checked_out, purchased,
					orders, revenue, net
				FROM (
					SELECT toBool(1) AS tracked, `+report.key+` AS key, `+report.source+` AS source, `+report.medium+` AS medium,
						sum(visits) AS count, sum(`+report.landed+`) AS landed, toUInt64(sum(`+report.landed+`) - sum(multi_page_visits)) AS bounced,
						sum(pageviews) AS page_views, sum(engaged_ms) AS engaged_ms, sum(product_visits) AS viewed,
						sum(cart_visits) AS carted, sum(checkout_visits) AS checked_out, sum(purchase_visits) AS purchased
					FROM `+report.table+`
					WHERE site_id = ? AND hour >= ? AND hour < ?`+narrow+`
					GROUP BY key, source, medium
					HAVING `+report.tagged+`
				) AS visited
				FULL OUTER JOIN (
					SELECT tracked,
						if(tracked, `+report.key+`, '') AS key,
						if(tracked, `+report.source+`, '') AS source,
						if(tracked, `+report.medium+`, '') AS medium,
						toInt64(countIf(kind = 'order')) AS orders, sum(gross_cents) + sum(refund_cents) AS revenue, sum(net_cents) AS net
					FROM (`+entries+`)
					WHERE `+boughtWhere+narrow+`
					GROUP BY tracked, key, source, medium
					HAVING NOT tracked OR (`+report.tagged+`)
				) AS bought USING (tracked, key, source, medium)
				ORDER BY tracked ASC, count DESC, revenue DESC, key, source, medium
				LIMIT ?`, args...)
		},
	)
	if err != nil {
		return sources, err
	}

	sources.NetSales = netSales
	for _, row := range rows {
		money := chooseMoney(netSales, row.Revenue, row.Net)
		if !row.Tracked {
			sources.Untracked = Untracked{Orders: row.Orders, Revenue: money}
			continue
		}
		sources.Rows = append(sources.Rows, Source{
			Key: row.Key, Source: row.Source, Medium: row.Medium, Visits: row.Visits,
			Orders: row.Orders, Revenue: money,
		})
	}
	if len(sources.Rows) > limit {
		sources.Rows = sources.Rows[:limit]
	}

	return sources, nil
}

// TopChannel is a channel group beside what it brought in each earlier
// period, in the order they were asked for.
type TopChannel struct {
	Source
	Against []ChannelBefore `json:"against"`
}

// ChannelBefore is a channel group in an earlier period. Revenue is nil
// where that period measured money differently: net sales never stand
// against what buyers paid.
type ChannelBefore struct {
	Visits  uint64 `json:"visits"`
	Orders  int64  `json:"orders"`
	Revenue *int64 `json:"revenue"`
}

// Channels are all channel groups of a period, the ones that brought the
// most money first.
type Channels struct {
	Period   Period       `json:"period"`
	Currency string       `json:"currency"`
	NetSales bool         `json:"netSales"`
	Rows     []TopChannel `json:"rows"`
}

// maxChannels is above the number of channel groups there are, so a report
// holds them all.
const maxChannels = 50

// Channels reads what each channel group brought in period and in each of
// the periods in against.
func (c *ClickHouse) Channels(ctx context.Context, siteID uint32, currency string, period Period, against []Period) (Channels, error) {
	reports := make([]Sources, len(against)+1)
	reads := make([]func(context.Context) error, len(reports))
	for i, period := range append([]Period{period}, against...) {
		reads[i] = func(ctx context.Context) error {
			var err error
			reports[i], err = c.Sources(ctx, siteID, currency, period, ByChannel, SourceFilter{}, maxChannels)
			return err
		}
	}
	if err := parallel(ctx, reads...); err != nil {
		return Channels{}, err
	}

	now, earlier := reports[0], reports[1:]
	channels := Channels{Period: period, Currency: currency, NetSales: now.NetSales, Rows: make([]TopChannel, len(now.Rows))}
	for i, row := range now.Rows {
		channels.Rows[i] = TopChannel{Source: row, Against: make([]ChannelBefore, len(earlier))}
		for j, report := range earlier {
			channels.Rows[i].Against[j] = report.before(row.Key, now.NetSales)
		}
	}
	slices.SortStableFunc(channels.Rows, func(a, b TopChannel) int { return cmp.Compare(b.Revenue, a.Revenue) })

	return channels, nil
}

func (s Sources) before(channel string, netSales bool) ChannelBefore {
	var row Source
	if index := slices.IndexFunc(s.Rows, func(r Source) bool { return r.Key == channel }); index >= 0 {
		row = s.Rows[index]
	}
	before := ChannelBefore{Visits: row.Visits.Count, Orders: row.Orders}
	if s.NetSales == netSales {
		before.Revenue = &row.Revenue
	}

	return before
}

// ChannelRevenue is a period's money per day and channel group, from the
// order ledger alone, measured like Sources. Orders no tracked visit
// carried have no channel; under a filter they are left out.
type ChannelRevenue struct {
	Period   Period          `json:"period"`
	Filter   SourceFilter    `json:"filter"`
	Currency string          `json:"currency"`
	NetSales bool            `json:"netSales"`
	Channels []ChannelSeries `json:"channels"`
}

// ChannelSeries holds one channel group's money on each day of the period.
type ChannelSeries struct {
	Key   string  `json:"key"`
	Total int64   `json:"total"`
	Days  []int64 `json:"days"`
}

// ChannelRevenue reads a site's money per day of period by the channel
// group its orders' carts arrived through, largest total first.
func (c *ClickHouse) ChannelRevenue(ctx context.Context, siteID uint32, currency string, period Period, filter SourceFilter) (ChannelRevenue, error) {
	filter = filter.Normalized(ByChannel)
	report := ChannelRevenue{Period: period, Filter: filter, Currency: currency, Channels: []ChannelSeries{}}

	narrow, narrowArgs := filter.where()
	entries, entriesArgs := touchEntries.query(siteID, currency, period)
	tracked := "1"
	if filter != (SourceFilter{}) {
		tracked = "tracked"
	}

	var (
		netSales bool
		rows     []struct {
			Day     time.Time `ch:"day"`
			Key     string    `ch:"key"`
			Revenue int64     `ch:"revenue"`
			Net     int64     `ch:"net"`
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
				SELECT toDate(occurred_at, ?) AS day, if(tracked, acquisition, '') AS key,
					sum(gross_cents) + sum(refund_cents) AS revenue, sum(net_cents) AS net
				FROM (`+entries+`)
				WHERE `+tracked+narrow+`
				GROUP BY day, key`, slices.Concat([]any{period.timezone()}, entriesArgs, narrowArgs)...)
		},
	)
	if err != nil {
		return report, err
	}
	report.NetSales = netSales

	byKey := map[string]int{}
	for _, row := range rows {
		index, ok := byKey[row.Key]
		if !ok {
			index = len(report.Channels)
			byKey[row.Key] = index
			report.Channels = append(report.Channels, ChannelSeries{Key: row.Key, Days: make([]int64, period.Days())})
		}
		money := chooseMoney(netSales, row.Revenue, row.Net)
		report.Channels[index].Days[period.From.DaysUntil(date.Of(row.Day))] += money
		report.Channels[index].Total += money
	}
	slices.SortFunc(report.Channels, func(a, b ChannelSeries) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Key, b.Key))
	})

	return report, nil
}
