package analytics

import (
	"context"
	"slices"
)

const hoursPerDay = 24

// Overview is a period beside the earlier ones it is held against. A single
// day is told by the hours of the site's clock, anything longer by its days.
type Overview struct {
	Period   Period    `json:"period"`
	Currency string    `json:"currency"`
	Hourly   bool      `json:"hourly"`
	Running  *Running  `json:"running"`
	Current  Stretch   `json:"current"`
	Against  []Earlier `json:"against"`
}

// Earlier is a stretch the period is held against, under the name that
// chose it.
type Earlier struct {
	Comparison Comparison `json:"comparison"`
	Period     Period     `json:"period"`
	Stretch
}

// Stretch is what happened in one period. While its last day is running,
// Totals stop at the same hour in every stretch of an overview. Slots are
// its hours or days; on a running day those of the earlier stretches go on
// until midnight, so a chart can show where that day went.
type Stretch struct {
	Totals Totals     `json:"totals"`
	Stock  StockViews `json:"stock"`
	Slots  []Slot     `json:"slots"`
}

// Slot holds the figures of one hour or day. Reached counts the visitors
// from the start of the stretch to the end of the slot, each of them once:
// unlike money, they cannot be added up.
type Slot struct {
	Gross     int64    `json:"gross"`
	Refunds   int64    `json:"refunds"`
	Revenue   int64    `json:"revenue"`
	Orders    int64    `json:"orders"`
	Visitors  uint64   `json:"visitors"`
	Converted uint64   `json:"converted"`
	Sales     *Sales   `json:"sales"`
	Reached   audience `json:"reached"`
}

// Overview reads a site's figures for period and for each comparison.
func (c *ClickHouse) Overview(ctx context.Context, siteID uint32, currency string, period Period, against []Comparison) (Overview, error) {
	overview := Overview{
		Period: period, Currency: currency, Hourly: period.Days() == 1, Running: period.running(),
		Against: make([]Earlier, len(against)),
	}

	reads := []func(context.Context) error{func(ctx context.Context) error {
		var err error
		overview.Current, err = c.stretch(ctx, siteID, currency, period, period)
		return err
	}}
	for i, comparison := range against {
		reads = append(reads, func(ctx context.Context) error {
			earlier := period.Against(comparison)
			shown := earlier
			if overview.Hourly {
				shown = earlier.whole()
			}
			stretch, err := c.stretch(ctx, siteID, currency, earlier, shown)
			overview.Against[i] = Earlier{Comparison: comparison, Period: earlier, Stretch: stretch}
			return err
		})
	}

	return overview, parallel(ctx, reads...)
}

// stretch reads shown slot by slot, but adds up only the slots of period,
// which may end earlier on the same day.
func (c *ClickHouse) stretch(ctx context.Context, siteID uint32, currency string, period, shown Period) (Stretch, error) {
	by := shown.slots()
	stretch := Stretch{Slots: make([]Slot, by.count)}

	var visits []Visits
	err := parallel(ctx,
		func(ctx context.Context) error {
			return c.conn.QueryRow(ctx, `
				SELECT sum(product_views), sum(out_of_stock_views)
				FROM site_hourly
				WHERE site_id = ? AND hour >= ? AND hour < ?`, siteID, period.start(), period.end()).Scan(&stretch.Stock.Views, &stretch.Stock.Unavailable)
		},
		func(ctx context.Context) error { return c.fillLedger(ctx, siteID, currency, by, stretch.Slots) },
		func(ctx context.Context) error { return c.fillAudience(ctx, siteID, by, stretch.Slots) },
		func(ctx context.Context) error {
			return c.conn.Select(ctx, &visits, `
				SELECT `+sumVisits+`
				FROM visit_hourly
				WHERE site_id = ? AND hour >= ? AND hour < ?`, siteID, period.start(), period.end())
		},
	)
	if err != nil {
		return Stretch{}, err
	}

	stretch.Totals = nothing()
	for _, slot := range stretch.Slots[:period.slotsBefore(shown)] {
		stretch.Totals = stretch.Totals.plus(Totals{Gross: slot.Gross, Refunds: slot.Refunds, Revenue: slot.Revenue, Orders: slot.Orders, Sales: slot.Sales})
		stretch.Totals.Visitors, stretch.Totals.Converted = slot.Reached.Visitors, slot.Reached.Converted
	}
	if len(visits) > 0 {
		stretch.Totals.Visits = visits[0]
	}

	return stretch, nil
}

// slotting is how a period falls into slots: how many there are, and the
// SQL that numbers the slot of an hour from 0.
type slotting struct {
	period Period
	count  int
	number string
	args   []any
}

func (p Period) slots() slotting {
	if p.Days() == 1 {
		return slotting{p, hoursPerDay, "toHour(hour, ?)", []any{p.timezone()}}
	}

	return slotting{p, p.Days(), "dateDiff('day', toDate(?), toDate(hour, ?))", []any{p.From.String(), p.timezone()}}
}

// slotsBefore counts the slots of shown that p covers. Only a single day
// cut before its midnight covers fewer than all.
func (p Period) slotsBefore(shown Period) int {
	if !p.end().Before(shown.end()) {
		return shown.slots().count
	}

	return p.end().In(p.location()).Hour()
}

func (c *ClickHouse) fillLedger(ctx context.Context, siteID uint32, currency string, by slotting, slots []Slot) error {
	var rows []struct {
		Slot int64 `ch:"slot"`
		ledgerSums
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT toInt64(`+by.number+`) AS slot, `+sumLedger+`
		FROM revenue_hourly
		WHERE site_id = ? AND currency = ? AND hour >= ? AND hour < ?
		GROUP BY slot`, slices.Concat(by.args, []any{siteID, currency, by.period.start(), by.period.end()})...)
	if err != nil {
		return err
	}

	for i := range slots {
		slots[i].Sales = &Sales{}
	}
	for _, row := range rows {
		slot, totals := &slots[row.Slot], row.totals()
		slot.Gross, slot.Refunds, slot.Revenue, slot.Orders, slot.Sales = totals.Gross, totals.Refunds, totals.Revenue, totals.Orders, totals.Sales
	}

	return nil
}

// fillAudience merges the visitors of each slot, and of all slots up to
// it. A slot nobody visited reached whom the one before it did.
func (c *ClickHouse) fillAudience(ctx context.Context, siteID uint32, by slotting, slots []Slot) error {
	var rows []struct {
		Slot      int64  `ch:"slot"`
		Visitors  uint64 `ch:"visitors"`
		Converted uint64 `ch:"converted"`
		Reached   uint64 `ch:"reached"`
		Bought    uint64 `ch:"bought"`
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT slot, finalizeAggregation(seen) AS visitors, finalizeAggregation(bought_in) AS converted,
			uniqMerge(seen) OVER so_far AS reached, uniqMerge(bought_in) OVER so_far AS bought
		FROM (
			SELECT toInt64(`+by.number+`) AS slot, uniqMergeState(visitors) AS seen, uniqMergeState(converted_visitors) AS bought_in
			FROM site_hourly
			WHERE site_id = ? AND hour >= ? AND hour < ?
			GROUP BY slot
		)
		WINDOW so_far AS (ORDER BY slot ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW)
		ORDER BY slot`, slices.Concat(by.args, []any{siteID, by.period.start(), by.period.end()})...)
	if err != nil {
		return err
	}

	for _, row := range rows {
		slots[row.Slot].Visitors, slots[row.Slot].Converted = row.Visitors, row.Converted
		slots[row.Slot].Reached = audience{Visitors: row.Reached, Converted: row.Bought}
	}
	for i := range slots[1:] {
		if slots[i+1].Reached.Visitors == 0 {
			slots[i+1].Reached = slots[i].Reached
		}
	}

	return nil
}
