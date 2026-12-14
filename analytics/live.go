package analytics

import (
	"context"
	"slices"
	"strings"
	"time"
)

// Live reads the last LiveMinutes of a site's raw events: no rollup counts
// by the minute. A visitor is active for activeFor after their last event.
const (
	LiveMinutes = 30
	activeFor   = 5 * time.Minute
)

// Activity is what is happening in a shop at At: the visitors active now,
// those seen in the last LiveMinutes, and the carts touched in those
// minutes that no purchase closed.
type Activity struct {
	At       time.Time `json:"at"`
	Active   uint64    `json:"active"`
	Visitors uint64    `json:"visitors"`
	Carts    uint64    `json:"carts"`
}

// Activity reads what is happening in a site right now; it is cheap
// enough for a page header.
func (c *ClickHouse) Activity(ctx context.Context, siteID uint32, now time.Time) (Activity, error) {
	now = now.UTC()
	activity := Activity{At: now}
	recent, args := lately(siteID, now)

	err := c.conn.QueryRow(fenced(ctx), `
		SELECT uniqIf(session_id, timestamp >= ?) AS active, uniq(session_id) AS visitors,
			toUInt64(uniqExactIf(cart_key, cart_key != '') - uniqExactIf(cart_key, cart_key != '' AND event_name = 'purchase')) AS carts
		FROM events
		WHERE `+recent, append([]any{now.Add(-activeFor)}, args...)...).
		Scan(&activity.Active, &activity.Visitors, &activity.Carts)

	return activity, err
}

// Arrival is the latest event a site's tracker sent: what kind, on which
// path and when.
type Arrival struct {
	Name string    `ch:"event_name" json:"name"`
	Path string    `ch:"path" json:"path"`
	At   time.Time `ch:"timestamp" json:"at"`
}

// LastArrival reads the latest event of the site's last LiveMinutes, or
// nil when none came in. Cheap enough to poll while a merchant installs
// the tracker.
func (c *ClickHouse) LastArrival(ctx context.Context, siteID uint32, now time.Time) (*Arrival, error) {
	recent, args := lately(siteID, now.UTC())
	var rows []Arrival
	err := c.conn.Select(fenced(ctx), &rows, `
		SELECT event_name, path, timestamp
		FROM events
		WHERE `+recent+`
		ORDER BY timestamp DESC
		LIMIT 1`, args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}

	return &rows[0], nil
}

// LiveCount is how many visitors one page, product, channel group or
// country had in the last LiveMinutes.
type LiveCount struct {
	Key      string `ch:"key" json:"key"`
	Visitors uint64 `ch:"visitors" json:"visitors"`
}

// Live is a site's last LiveMinutes. Minutes counts the visitors of each
// minute, oldest first, the running one last. Pages and products count
// the visitors who viewed them, sources and countries those who came that
// way or from there. Orders come from the order ledger alone.
type Live struct {
	Activity
	Minutes   []uint64     `json:"minutes"`
	Pages     []LiveCount  `json:"pages"`
	Products  []LiveCount  `json:"products"`
	Sources   []LiveCount  `json:"sources"`
	Countries []LiveCount  `json:"countries"`
	Orders    RecentOrders `json:"orders"`
}

// Live reads a site's last minutes, its lists at most limit long, and the
// recent orders in the given currency.
func (c *ClickHouse) Live(ctx context.Context, siteID uint32, currency string, now time.Time, limit int) (Live, error) {
	now = now.UTC()
	live := Live{
		Activity:  Activity{At: now},
		Minutes:   make([]uint64, LiveMinutes),
		Pages:     []LiveCount{},
		Products:  []LiveCount{},
		Sources:   []LiveCount{},
		Countries: []LiveCount{},
	}

	err := parallel(ctx,
		func(ctx context.Context) error {
			return c.addActivityAndMinutes(ctx, siteID, now, &live)
		},
		func(ctx context.Context) error {
			return c.addLiveLists(ctx, siteID, now, limit, &live)
		},
		func(ctx context.Context) error {
			var err error
			live.Orders, err = c.RecentOrders(ctx, siteID, currency, now)
			return err
		},
	)

	return live, err
}

// addActivityAndMinutes reads both the 30-minute Activity totals and the
// per-minute visitor counts in one scan of raw events.
func (c *ClickHouse) addActivityAndMinutes(ctx context.Context, siteID uint32, now time.Time, live *Live) error {
	recent, args := lately(siteID, now)
	var rows []struct {
		IsTotal  uint64    `ch:"is_total"`
		Minute   time.Time `ch:"minute"`
		Visitors uint64    `ch:"visitors"`
		Active   uint64    `ch:"active"`
		Carts    uint64    `ch:"carts"`
	}
	err := c.conn.Select(fenced(ctx), &rows, `
		SELECT
			grouping(minute) AS is_total,
			toStartOfMinute(timestamp) AS minute,
			uniq(session_id) AS visitors,
			uniqIf(session_id, timestamp >= ?) AS active,
			toUInt64(uniqExactIf(cart_key, cart_key != '') - uniqExactIf(cart_key, cart_key != '' AND event_name = 'purchase')) AS carts
		FROM events
		WHERE `+recent+`
		GROUP BY GROUPING SETS ((minute), ())`, append([]any{now.Add(-activeFor)}, args...)...)
	if err != nil {
		return err
	}

	since := liveSince(now)
	for _, row := range rows {
		if row.IsTotal == 1 {
			live.Active, live.Visitors, live.Carts = row.Active, row.Visitors, row.Carts
			continue
		}
		if minute := int(row.Minute.Sub(since) / time.Minute); minute >= 0 && minute < len(live.Minutes) {
			live.Minutes[minute] = row.Visitors
		}
	}

	return nil
}

// addLiveLists reads the four lists in one pass over the events, filtering
// empty keys before GROUP BY so non-matching events never enter the hash table.
func (c *ClickHouse) addLiveLists(ctx context.Context, siteID uint32, now time.Time, limit int, live *Live) error {
	recent, args := lately(siteID, now)
	var rows []struct {
		List string `ch:"list"`
		LiveCount
	}
	err := c.conn.Select(fenced(ctx), &rows, `
		SELECT entry.1 AS list, entry.2 AS key, uniq(session_id) AS visitors
		FROM events
		ARRAY JOIN arrayFilter(e -> e.2 != '', [
			('pages', if(event_name = 'page_view', path, '')),
			('products', if(event_name = 'product_view', sku, '')),
			('sources', toString(acquisition)),
			('countries', toString(country))
		]) AS entry
		WHERE `+recent+`
		GROUP BY list, key
		ORDER BY list, visitors DESC, key
		LIMIT ? BY list`, append(args, limit)...)
	if err != nil {
		return err
	}

	lists := map[string]*[]LiveCount{"pages": &live.Pages, "products": &live.Products, "sources": &live.Sources, "countries": &live.Countries}
	for _, row := range rows {
		*lists[row.List] = append(*lists[row.List], row.LiveCount)
	}

	return nil
}

// liveSince is the start of the oldest of the last LiveMinutes.
func liveSince(now time.Time) time.Time {
	return now.Truncate(time.Minute).Add(-(LiveMinutes - 1) * time.Minute)
}

// lately bounds a read of raw events to a site's last minutes. Naming the
// 10-minute blocks they fall in lets the primary key skip the rest of the day.
func lately(siteID uint32, now time.Time) (string, []any) {
	since := liveSince(now)
	return `site_id = ? AND toStartOfTenMinutes(timestamp) >= ? AND toStartOfTenMinutes(timestamp) <= ?
			AND timestamp >= ? AND timestamp <= ?`,
		[]any{siteID, since.Truncate(10 * time.Minute), now.Truncate(10 * time.Minute), since, now}
}

// fenced bounds a raw read so that a busy shop's minute can never stall
// the server: Live polls, and a slow answer is worth less than none.
func fenced(ctx context.Context) context.Context {
	return limited(ctx, 5*time.Second, 256<<20)
}

// orderWindows are the spans RecentOrders may cover, shortest first, each
// cut into orderBuckets. A bucket that usually holds usualPerBucket orders
// shows the shop's rhythm instead of single orders.
var orderWindows = []time.Duration{time.Hour, 6 * time.Hour, 24 * time.Hour}

const (
	orderBuckets   = 12
	usualPerBucket = 3
	usualDays      = 7
)

// RecentOrders are the orders placed in the last Minutes, bucket by bucket,
// next to what the same minutes of the usualDays before usually brought.
// The window follows the shop's usual volume, never the current one: a
// broken checkout shows as a flat line in the familiar window. Money is
// the net sales of the orders once every one of them splits its money,
// else what buyers paid; refunds and cancellations take nothing back here.
type RecentOrders struct {
	Minutes  int           `json:"minutes"`
	Currency string        `json:"currency"`
	NetSales bool          `json:"netSales"`
	Buckets  []OrderBucket `json:"buckets"`
}

// OrderBucket holds the orders placed from Start for the bucket's length,
// and the daily mean of the same minutes before.
type OrderBucket struct {
	Start       time.Time `json:"start"`
	Orders      int64     `json:"orders"`
	Money       int64     `json:"money"`
	UsualOrders float64   `json:"usualOrders"`
	UsualMoney  float64   `json:"usualMoney"`
}

// RecentOrders reads a site's latest orders in one currency from the order
// ledger, in a window long enough for its usual volume.
func (c *ClickHouse) RecentOrders(ctx context.Context, siteID uint32, currency string, now time.Time) (RecentOrders, error) {
	now = now.UTC()
	window, err := c.orderWindow(ctx, siteID, currency, now)
	if err != nil {
		return RecentOrders{}, err
	}
	bucket := window / orderBuckets
	recent := RecentOrders{Minutes: int(window / time.Minute), Currency: currency, Buckets: make([]OrderBucket, orderBuckets)}
	for i := range recent.Buckets {
		recent.Buckets[i].Start = now.Add(-window + time.Duration(i)*bucket)
	}

	// Each day's window ends at the same time of day as today's; the ranges
	// keep the read to those minutes of the ledger.
	ranges, args := make([]string, 0, usualDays+1), []any{now, siteID, currency}
	for day := range usualDays + 1 {
		end := now.AddDate(0, 0, -day)
		ranges, args = append(ranges, "occurred_at > ? AND occurred_at <= ?"), append(args, end.Add(-window), end)
	}

	var rows []struct {
		Day        int64  `ch:"day"`
		Bucket     int64  `ch:"bucket"`
		Orders     int64  `ch:"orders"`
		Gross      int64  `ch:"gross"`
		Net        int64  `ch:"net"`
		Unitemized uint64 `ch:"unitemized"`
	}
	err = c.conn.Select(ctx, &rows, `
		SELECT intDiv(age, 86400) AS day, intDiv(? - 1 - age % 86400, ?) AS bucket,
			toInt64(count()) AS orders, sum(gross_cents) AS gross, sum(net_cents) AS net, countIf(NOT itemized) AS unitemized
		FROM (
			SELECT dateDiff('second', occurred_at, ?) AS age, gross_cents, net_cents, itemized
			FROM order_ledger
			WHERE site_id = ? AND currency = ? AND kind = 'order' AND (`+strings.Join(ranges, " OR ")+`)
		)
		GROUP BY day, bucket`, slices.Concat([]any{int64(window / time.Second), int64(bucket / time.Second)}, args)...)
	if err != nil {
		return recent, err
	}

	recent.NetSales = true
	for _, row := range rows {
		recent.NetSales = recent.NetSales && row.Unitemized == 0
	}
	for _, row := range rows {
		money := row.Gross
		if recent.NetSales {
			money = row.Net
		}
		b := &recent.Buckets[row.Bucket]
		if row.Day == 0 {
			b.Orders, b.Money = row.Orders, money
			continue
		}
		b.UsualOrders += float64(row.Orders) / usualDays
		b.UsualMoney += float64(money) / usualDays
	}

	return recent, nil
}

// orderWindow is the shortest of orderWindows in whose buckets the site
// usually places usualPerBucket orders, judged by the usualDays before now.
func (c *ClickHouse) orderWindow(ctx context.Context, siteID uint32, currency string, now time.Time) (time.Duration, error) {
	hour := now.Truncate(time.Hour)
	var orders int64
	err := c.conn.QueryRow(ctx, `
		SELECT sum(orders) FROM revenue_hourly
		WHERE site_id = ? AND currency = ? AND hour >= ? AND hour < ?`,
		siteID, currency, hour.AddDate(0, 0, -usualDays), hour).Scan(&orders)
	if err != nil {
		return 0, err
	}

	perDay := float64(orders) / usualDays
	for _, window := range orderWindows {
		if perDay*float64(window/orderBuckets)/float64(24*time.Hour) >= usualPerBucket {
			return window, nil
		}
	}

	return orderWindows[len(orderWindows)-1], nil
}
