package analytics

import (
	"context"
	"slices"
)

// JourneyBand counts the buyers whose way to a first purchase took at least
// From and less than To days or visits. The last band has no upper end:
// its To is zero.
type JourneyBand struct {
	From   int    `json:"from"`
	To     int    `json:"to"`
	Buyers uint64 `json:"buyers"`
}

var (
	dayBands   = []JourneyBand{{From: 0, To: 1}, {From: 1, To: 2}, {From: 2, To: 8}, {From: 8, To: 15}, {From: 15, To: 31}, {From: 31}}
	visitBands = []JourneyBand{{From: 1, To: 2}, {From: 2, To: 3}, {From: 3, To: 4}, {From: 4, To: 6}, {From: 6, To: 11}, {From: 11}}
)

// Journeys is how long the consented visitors who first bought in a period
// took from their first visit: in the site's days between the two, and in
// visits up to the day of the purchase, that day's all included. Only
// visitors who consented can be followed across days, and only their visits
// after consenting count, so PurchaseVisits tells how many of the period's
// buying visits Consented covers.
type Journeys struct {
	Period         Period        `json:"period"`
	Buyers         uint64        `json:"buyers"`
	MedianDays     int           `json:"medianDays"`
	MedianVisits   int           `json:"medianVisits"`
	Days           []JourneyBand `json:"days"`
	Visits         []JourneyBand `json:"visits"`
	Consented      uint64        `json:"consented"`
	PurchaseVisits uint64        `json:"purchaseVisits"`
}

// Journeys reads the way to a first purchase for the consented visitors of
// a site who bought in period. consented_purchases finds the period's buyers
// by (site_id, hour), and consented_visits is ordered by (site_id, visitor_id)
// so only those buyers' trails are read.
func (c *ClickHouse) Journeys(ctx context.Context, siteID uint32, period Period) (Journeys, error) {
	report := Journeys{Period: period, Days: slices.Clone(dayBands), Visits: slices.Clone(visitBands)}

	err := c.conn.QueryRow(ctx, `
		SELECT sum(consented_purchase_visits), sum(purchase_visits)
		FROM visit_hourly
		WHERE site_id = ? AND hour >= ? AND hour < ?`,
		siteID, period.start(), period.end(),
	).Scan(&report.Consented, &report.PurchaseVisits)
	if err != nil || report.Consented == 0 {
		return report, err
	}

	var rows []struct {
		Days   int64  `ch:"days"`
		Visits uint64 `ch:"visits"`
		Buyers uint64 `ch:"buyers"`
	}
	err = c.conn.Select(history(ctx), &rows, `
		SELECT dateDiff('day', first_seen, first_purchase) AS days,
			arraySum(arrayMap(d -> if(d.1 <= first_purchase, d.2, 0), trail)) AS visits,
			count() AS buyers
		FROM (
			SELECT visitor_id, min(day) AS first_seen, min(if(bought, day, toDate('2149-06-06'))) AS first_purchase,
				groupArray((day, visits)) AS trail
			FROM (
				SELECT visitor_id, toDate(hour, ?) AS day, sum(visits) AS visits, sum(purchase_visits) > 0 AS bought
				FROM consented_visits
				WHERE site_id = ? AND hour < ? AND visitor_id IN (
					SELECT DISTINCT visitor_id FROM consented_purchases
					WHERE site_id = ? AND hour >= ? AND hour < ?
				)
				GROUP BY visitor_id, day
			)
			GROUP BY visitor_id
			HAVING first_purchase >= toDate(?) AND first_purchase <= toDate(?)
		)
		GROUP BY days, visits`,
		period.timezone(), siteID, period.end(), siteID, period.start(), period.end(), period.From.String(), period.To.String())
	if err != nil {
		return report, err
	}

	var days, visits []weighted
	for _, row := range rows {
		report.Buyers += row.Buyers
		count(report.Days, int(row.Days), row.Buyers)
		count(report.Visits, int(row.Visits), row.Buyers)
		days = append(days, weighted{int(row.Days), row.Buyers})
		visits = append(visits, weighted{int(row.Visits), row.Buyers})
	}
	report.MedianDays, report.MedianVisits = median(days), median(visits)

	return report, nil
}

func count(bands []JourneyBand, value int, buyers uint64) {
	for i := range bands {
		if value >= bands[i].From && (value < bands[i].To || bands[i].To == 0) {
			bands[i].Buyers += buyers
			return
		}
	}
}

type weighted struct {
	value  int
	weight uint64
}

// median is the lower median of values counted weight times each.
func median(values []weighted) int {
	slices.SortFunc(values, func(a, b weighted) int { return a.value - b.value })
	var total, seen uint64
	for _, v := range values {
		total += v.weight
	}
	for _, v := range values {
		if seen += v.weight; 2*seen >= total {
			return v.value
		}
	}

	return 0
}
