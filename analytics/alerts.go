package analytics

import (
	"context"
	"time"
)

const week = 7 * 24 * time.Hour

// OrderGap compares a site's orders of the last hours with what the same
// hours of the four weeks before brought, so a shop's quiet nights never
// look like an outage and its busy afternoons do.
type OrderGap struct {
	// Orders counts the orders of the window and of the hour running now.
	Orders int64 `json:"orders"`
	// Expected is the mean of the window's complete hours in the four weeks before.
	Expected float64 `json:"expected"`
	// LastOrder is the hour of the last order in five weeks, or zero.
	LastOrder time.Time `json:"lastOrder"`
}

// OrderGap reads the hours before now's own; an order in the hour running
// now counts too, so the first order ends a gap at once.
func (c *ClickHouse) OrderGap(ctx context.Context, siteID uint32, now time.Time, hours int) (OrderGap, error) {
	end := now.UTC().Truncate(time.Hour)
	var row struct {
		Orders   int64     `ch:"recent_orders"`
		Expected float64   `ch:"expected"`
		Last     time.Time `ch:"last"`
	}
	err := c.conn.QueryRow(ctx, `
		WITH dateDiff('hour', hour, ?) AS before, intDiv(before - 1, 168) AS weeks_ago
		SELECT
			sumIf(orders, before <= ?) AS recent_orders,
			sumIf(orders, before > 0 AND (before - 1) % 168 < ? AND weeks_ago BETWEEN 1 AND 4) / 4 AS expected,
			maxIf(hour, orders > 0) AS last
		FROM revenue_hourly
		WHERE site_id = ? AND hour >= ?`,
		end, hours, hours, siteID, end.Add(-5*week)).ScanStruct(&row)
	if err != nil {
		return OrderGap{}, err
	}

	gap := OrderGap{Orders: row.Orders, Expected: row.Expected}
	if row.Last.Unix() > 0 {
		gap.LastOrder = row.Last
	}

	return gap, nil
}

// ConversionShift holds the conversion of the last day and of the four
// weeks before it. The day ends an hour ago: a visit that began in the
// last hour may still buy, so counting it would make every hour look like
// a drop.
type ConversionShift struct {
	Visits            uint64 `ch:"day_visits" json:"visits"`
	Purchases         uint64 `ch:"day_purchases" json:"purchases"`
	BaselineVisits    uint64 `ch:"baseline_visits" json:"baselineVisits"`
	BaselinePurchases uint64 `ch:"baseline_purchases" json:"baselinePurchases"`
}

func (s ConversionShift) Rate() float64 {
	return rate(s.Purchases, s.Visits)
}

func (s ConversionShift) BaselineRate() float64 {
	return rate(s.BaselinePurchases, s.BaselineVisits)
}

func rate(part, whole uint64) float64 {
	if whole == 0 {
		return 0
	}

	return float64(part) / float64(whole)
}

func (c *ClickHouse) ConversionShift(ctx context.Context, siteID uint32, now time.Time) (ConversionShift, error) {
	end := now.UTC().Truncate(time.Hour).Add(-time.Hour)
	start := end.Add(-24 * time.Hour)
	var shift ConversionShift
	err := c.conn.QueryRow(ctx, `
		SELECT
			sumIf(visits, hour >= ?) AS day_visits,
			sumIf(purchase_visits, hour >= ?) AS day_purchases,
			sumIf(visits, hour < ?) AS baseline_visits,
			sumIf(purchase_visits, hour < ?) AS baseline_purchases
		FROM visit_hourly
		WHERE site_id = ? AND hour >= ? AND hour < ?`,
		start, start, start, start, siteID, start.Add(-4*week), end).ScanStruct(&shift)

	return shift, err
}
