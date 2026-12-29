package analytics

import (
	"context"
	"time"

	"go.laravel.com/date"
)

// Totals are a site's figures for one day or period. Amounts are minor
// units of the site's currency and count on the day the money moves:
// Gross is what buyers paid for their orders, tax and shipping included,
// and Refunds the positive amount taken back by refunds and cancellations,
// so Revenue is Gross minus Refunds. Orders count on the day they are
// placed; a later cancellation takes back their money, never the order.
// Converted counts the visitors whose tracked session included a purchase;
// conversion divides it by Visitors, never Orders, which may come from
// untracked sessions. Sales is nil unless every ledger entry of the day or
// period is itemized.
type Totals struct {
	Gross     int64  `json:"gross"`
	Refunds   int64  `json:"refunds"`
	Revenue   int64  `json:"revenue"`
	Orders    int64  `json:"orders"`
	Visitors  uint64 `json:"visitors"`
	Converted uint64 `json:"converted"`
	Visits    Visits `json:"visits"`
	Sales     *Sales `json:"sales"`
}

// Sales are the figures in Shopify's terms, all excluding tax but Tax.
// Gross is the goods of the orders placed before discounts, Discounts what
// was taken off them, and Returns the positive value after discounts of the
// goods refunds and cancellations gave back, so Net is Gross minus Discounts
// minus Returns. Shipping and Tax are net of what was given back of them,
// so Net plus Shipping plus Tax is the Revenue.
type Sales struct {
	Gross     int64 `json:"gross"`
	Discounts int64 `json:"discounts"`
	Returns   int64 `json:"returns"`
	Net       int64 `json:"net"`
	Shipping  int64 `json:"shipping"`
	Tax       int64 `json:"tax"`
}

// nothing is the figures of a day without a single entry: no sales is
// itemized sales of zero, unlike a day with an unitemized entry.
func nothing() Totals {
	return Totals{Sales: &Sales{}}
}

func (t Totals) plus(other Totals) Totals {
	return Totals{
		Gross:     t.Gross + other.Gross,
		Refunds:   t.Refunds + other.Refunds,
		Revenue:   t.Revenue + other.Revenue,
		Orders:    t.Orders + other.Orders,
		Visitors:  t.Visitors + other.Visitors,
		Converted: t.Converted + other.Converted,
		Visits:    t.Visits.plus(other.Visits),
		Sales:     t.Sales.plus(other.Sales),
	}
}

func (s *Sales) plus(other *Sales) *Sales {
	if s == nil || other == nil {
		return nil
	}

	return &Sales{
		Gross:     s.Gross + other.Gross,
		Discounts: s.Discounts + other.Discounts,
		Returns:   s.Returns + other.Returns,
		Net:       s.Net + other.Net,
		Shipping:  s.Shipping + other.Shipping,
		Tax:       s.Tax + other.Tax,
	}
}

// PulseDay pairs a day with the day at the same position of the previous period.
type PulseDay struct {
	Date     date.Date `json:"date"`
	Current  Totals    `json:"current"`
	Previous Totals    `json:"previous"`
}

// Pulse names the period it was read for, so a late answer for an earlier
// choice can never pass for the figures of the current one.
type Pulse struct {
	Period   Period     `json:"period"`
	Currency string     `json:"currency"`
	Current  Totals     `json:"current"`
	Previous Totals     `json:"previous"`
	Days     []PulseDay `json:"days"`
}

// Pulse reads a site's figures for period and for the period of the same
// length before it, each grouped into the site's days. Revenue counts only
// the given currency; a site's other currencies are never mixed in.
func (c *ClickHouse) Pulse(ctx context.Context, siteID uint32, currency string, period Period) (Pulse, error) {
	previous := period.Previous()

	var (
		revenueByDay    map[date.Date]Totals
		audienceDays    map[date.Date]audience
		current, before audience
		visitsByDay     map[date.Date]Visits
	)
	err := parallel(ctx,
		func(ctx context.Context) error {
			var err error
			revenueByDay, err = c.revenueByDay(ctx, siteID, currency, period, previous)
			return err
		},
		func(ctx context.Context) error {
			var err error
			audienceDays, current, before, err = c.audienceByDayAndTotal(ctx, siteID, period, previous)
			return err
		},
		func(ctx context.Context) error {
			var err error
			visitsByDay, err = c.visitsByDay(ctx, siteID, period, previous)
			return err
		},
	)
	if err != nil {
		return Pulse{}, err
	}

	on := func(day date.Date) Totals {
		totals, ok := revenueByDay[day]
		if !ok {
			totals = nothing()
		}
		if a, ok := audienceDays[day]; ok {
			totals.Visitors, totals.Converted = a.Visitors, a.Converted
		}
		if v, ok := visitsByDay[day]; ok {
			totals.Visits = v
		}
		return totals
	}

	pulse := Pulse{Period: period, Currency: currency, Current: nothing(), Previous: nothing(), Days: make([]PulseDay, period.Days())}
	for i := range pulse.Days {
		day := PulseDay{Date: period.From.AddDays(i), Current: on(period.From.AddDays(i)), Previous: on(previous.From.AddDays(i))}
		pulse.Days[i] = day
		pulse.Current = pulse.Current.plus(day.Current)
		pulse.Previous = pulse.Previous.plus(day.Previous)
	}

	// A visitor seen on several days is one visitor of the period, so the
	// period's counts come from the period-wide grouping set instead of summing the days.
	pulse.Current.Visitors, pulse.Current.Converted = current.Visitors, current.Converted
	pulse.Previous.Visitors, pulse.Previous.Converted = before.Visitors, before.Converted

	return pulse, nil
}

// The two periods never overlap: the previous one ends before the current
// one starts, so their days can share one map.
func (c *ClickHouse) revenueByDay(ctx context.Context, siteID uint32, currency string, period, previous Period) (map[date.Date]Totals, error) {
	var rows []struct {
		Day time.Time `ch:"day"`
		ledgerSums
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT toDate(hour, ?) AS day, `+sumLedger+`
		FROM revenue_hourly
		WHERE site_id = ? AND currency = ? AND (hour >= ? AND hour < ? OR hour >= ? AND hour < ?)
		GROUP BY day`, period.timezone(), siteID, currency, previous.start(), previous.end(), period.start(), period.end())
	if err != nil {
		return nil, err
	}

	daily := make(map[date.Date]Totals, 2*period.Days())
	for _, row := range rows {
		daily[date.Of(row.Day)] = row.totals()
	}

	return daily, nil
}

// ledgerSums are the sums of revenue_hourly that sumLedger selects.
type ledgerSums struct {
	Gross      int64 `ch:"gross"`
	Refunds    int64 `ch:"refunds"`
	Orders     int64 `ch:"orders"`
	Net        int64 `ch:"net"`
	Discounts  int64 `ch:"discounts"`
	Returns    int64 `ch:"returns"`
	Shipping   int64 `ch:"shipping"`
	Tax        int64 `ch:"tax"`
	Unitemized int64 `ch:"unitemized"`
}

const sumLedger = `sum(gross_cents) AS gross, -sum(refund_cents) AS refunds, sum(orders) AS orders,
			sum(net_cents) AS net, sum(discount_cents) AS discounts, -sum(returns_cents) AS returns,
			sum(shipping_cents) AS shipping, sum(tax_cents) AS tax, sum(unitemized) AS unitemized`

func (s ledgerSums) totals() Totals {
	totals := Totals{Gross: s.Gross, Refunds: s.Refunds, Revenue: s.Gross - s.Refunds, Orders: s.Orders}
	if s.Unitemized == 0 {
		totals.Sales = &Sales{
			Gross:     s.Net + s.Returns + s.Discounts,
			Discounts: s.Discounts,
			Returns:   s.Returns,
			Net:       s.Net,
			Shipping:  s.Shipping,
			Tax:       s.Tax,
		}
	}

	return totals
}

type audience struct {
	Visitors  uint64 `json:"visitors"`
	Converted uint64 `json:"converted"`
}

// audienceByDayAndTotal reads both per-day and period-merged visitor counts in
// one scan of site_hourly using GROUPING SETS.
func (c *ClickHouse) audienceByDayAndTotal(ctx context.Context, siteID uint32, period, previous Period) (daily map[date.Date]audience, current, before audience, err error) {
	var rows []struct {
		IsTotal   uint64    `ch:"is_total"`
		Current   bool      `ch:"current"`
		Day       time.Time `ch:"day"`
		Visitors  uint64    `ch:"visitors"`
		Converted uint64    `ch:"converted"`
	}
	err = c.conn.Select(ctx, &rows, `
		SELECT
			grouping(day) AS is_total,
			toBool(hour >= ?) AS current,
			toDate(hour, ?) AS day,
			uniqMerge(visitors) AS visitors,
			uniqMerge(converted_visitors) AS converted
		FROM site_hourly
		WHERE site_id = ? AND (hour >= ? AND hour < ? OR hour >= ? AND hour < ?)
		GROUP BY GROUPING SETS ((current, day), (current))`,
		period.start(), period.timezone(), siteID, previous.start(), previous.end(), period.start(), period.end())
	if err != nil {
		return nil, audience{}, audience{}, err
	}

	daily = make(map[date.Date]audience, 2*period.Days())
	for _, row := range rows {
		a := audience{Visitors: row.Visitors, Converted: row.Converted}
		if row.IsTotal == 1 {
			if row.Current {
				current = a
			} else {
				before = a
			}
			continue
		}
		daily[date.Of(row.Day)] = a
	}

	return daily, current, before, nil
}
