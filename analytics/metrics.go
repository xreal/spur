package analytics

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"

	"app/analytics/catalog"
)

// Series is one catalog metric over a period, split into rows: one row for
// a total, one per day, or the largest values of another dimension. Money
// is in minor units of the site's currency, a share is a ratio.
type Series struct {
	Period Period         `json:"period"`
	Metric string         `json:"metric"`
	Unit   catalog.Unit   `json:"unit"`
	Format catalog.Format `json:"format"`
	Rows   []catalog.Row  `json:"rows"`
}

// Metric reads a widget's query from the catalog. A metric over rows per
// session reads at most its last MaxDays days of the period, and Series
// names the period it read. Both metrics of a derived one are read at once.
func (c *ClickHouse) Metric(ctx context.Context, siteID uint32, currency string, period Period, query catalog.Query) (Series, error) {
	plan, err := catalog.Prepare(query)
	if err != nil {
		return Series{}, err
	}
	if days := plan.MaxDays(); days > 0 {
		period = period.last(days)
		// Session rows grow with traffic: aggregating them in key order
		// keeps memory flat, the limits keep a huge shop from stalling.
		ctx = clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{
			"optimize_aggregation_in_order": 1,
			"max_execution_time":            10,
			"max_memory_usage":              256 << 20,
		}))
	}

	statements := plan.Statements(siteID, currency, catalog.Window{Start: period.start(), End: period.end(), Zone: period.timezone()})
	results := make([][]catalog.Row, len(statements))
	reads := make([]func(context.Context) error, len(statements))
	for i, statement := range statements {
		reads[i] = func(ctx context.Context) error {
			return c.conn.Select(ctx, &results[i], statement.SQL, statement.Args...)
		}
	}
	if err := parallel(ctx, reads...); err != nil {
		return Series{}, err
	}

	rows := plan.Rows(results...)
	if rows == nil {
		rows = []catalog.Row{}
	}

	return Series{Period: period, Metric: plan.Metric.ID, Unit: plan.Unit, Format: plan.Unit.Format(), Rows: rows}, nil
}
