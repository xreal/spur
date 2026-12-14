package analytics

import (
	"context"
	"time"
)

// Tracking tells whether a site's tracker is reaching Spur: the start of
// the latest hour it sent events in, ever, and in period how many visitors
// it saw and how many of them consented to full recognition. LastHour is
// nil for a site that never sent an event.
type Tracking struct {
	Period            Period     `json:"period"`
	LastHour          *time.Time `json:"lastHour"`
	Visitors          uint64     `json:"visitors"`
	ConsentedVisitors uint64     `json:"consentedVisitors"`
}

// Tracking reads the site's tracking from site_hourly, never raw events.
// The latest hour is read in order from the tail of the site's primary key
// so period reads never scan older partitions.
func (c *ClickHouse) Tracking(ctx context.Context, siteID uint32, period Period) (Tracking, error) {
	var row struct {
		LastHour          time.Time `ch:"last_hour"`
		Visitors          uint64    `ch:"visitors"`
		ConsentedVisitors uint64    `ch:"consented_visitors"`
	}
	err := c.conn.QueryRow(ctx, `
		SELECT
			coalesce((SELECT hour FROM site_hourly WHERE site_id = ? ORDER BY hour DESC LIMIT 1), toDateTime(0, 'UTC')) AS last_hour,
			uniqMerge(visitors) AS visitors,
			uniqMerge(consented_visitors) AS consented_visitors
		FROM site_hourly
		WHERE site_id = ? AND hour >= ? AND hour < ?`, siteID, siteID, period.start(), period.end()).ScanStruct(&row)
	if err != nil {
		return Tracking{}, err
	}

	tracking := Tracking{Period: period, Visitors: row.Visitors, ConsentedVisitors: row.ConsentedVisitors}
	if row.LastHour.Unix() > 0 {
		tracking.LastHour = &row.LastHour
	}

	return tracking, nil
}
