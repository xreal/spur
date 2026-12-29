package analytics

import (
	"context"
	"time"

	"go.laravel.com/date"
)

// Visits count the visits that began in a day or period by how far they
// got. A visit is a stretch of a session's activity: a pause of 30 minutes
// starts the next, so one visitor may visit several times a day. Landed
// counts the visits that saw a page and Bounced those that saw no second
// one; visits of shops that send no page views never land.
type Visits struct {
	Count         uint64 `ch:"count" json:"count"`
	Landed        uint64 `ch:"landed" json:"landed"`
	Bounced       uint64 `ch:"bounced" json:"bounced"`
	PageViews     uint64 `ch:"page_views" json:"pageViews"`
	EngagedMillis uint64 `ch:"engaged_ms" json:"engagedMillis"`
	Viewed        uint64 `ch:"viewed" json:"viewed"`
	Carted        uint64 `ch:"carted" json:"carted"`
	CheckedOut    uint64 `ch:"checked_out" json:"checkedOut"`
	Purchased     uint64 `ch:"purchased" json:"purchased"`
}

func (v Visits) plus(other Visits) Visits {
	return Visits{
		Count:         v.Count + other.Count,
		Landed:        v.Landed + other.Landed,
		Bounced:       v.Bounced + other.Bounced,
		PageViews:     v.PageViews + other.PageViews,
		EngagedMillis: v.EngagedMillis + other.EngagedMillis,
		Viewed:        v.Viewed + other.Viewed,
		Carted:        v.Carted + other.Carted,
		CheckedOut:    v.CheckedOut + other.CheckedOut,
		Purchased:     v.Purchased + other.Purchased,
	}
}

const sumVisits = `sum(visits) AS count, sum(paged_visits) AS landed,
			toUInt64(sum(paged_visits) - sum(multi_page_visits)) AS bounced, sum(pageviews) AS page_views,
			sum(engaged_ms) AS engaged_ms, sum(product_visits) AS viewed, sum(cart_visits) AS carted,
			sum(checkout_visits) AS checked_out, sum(purchase_visits) AS purchased`

// Visits are summed, never merged: each counts once, on the day it began.
func (c *ClickHouse) visitsByDay(ctx context.Context, siteID uint32, period, previous Period) (map[date.Date]Visits, error) {
	var rows []struct {
		Day time.Time `ch:"day"`
		Visits
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT
			toDate(hour, ?) AS day, `+sumVisits+`
		FROM visit_hourly
		WHERE site_id = ? AND (hour >= ? AND hour < ? OR hour >= ? AND hour < ?)
		GROUP BY day`, period.timezone(), siteID, previous.start(), previous.end(), period.start(), period.end())
	if err != nil {
		return nil, err
	}

	daily := make(map[date.Date]Visits, len(rows))
	for _, row := range rows {
		daily[date.Of(row.Day)] = row.Visits
	}

	return daily, nil
}
