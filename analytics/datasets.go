package analytics

import (
	"context"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	"app/analytics/catalog"
	"app/datasets"
)

// RecordDatasetDeltas appends one batch of dataset changes as a single
// block. The token makes the insert idempotent, so a batch whose
// acknowledgement got lost is skipped when it is sent again.
func (c *ClickHouse) RecordDatasetDeltas(ctx context.Context, token string, deltas []datasets.Delta) error {
	ctx = clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{
		"insert_deduplication_token": token,
		"async_insert":               0,
	}))

	batch, err := c.conn.PrepareBatch(ctx, `INSERT INTO dataset_values (site_id, dataset, day, channel, key, value, entries)`)
	if err != nil {
		return err
	}
	defer batch.Close()

	for _, d := range deltas {
		if err := batch.Append(d.SiteID, string(d.Dataset), d.Day.In(time.UTC), d.Channel, d.Key, d.Value, d.Entries); err != nil {
			return err
		}
	}

	return batch.Send()
}

// CostCoverage is how much of what a period sold has a unit cost: units
// and line revenue spur.js saw bought, in total and of the SKUs with a
// cost on the day they sold, and the best sellers still without one.
type CostCoverage struct {
	Period        Period        `json:"period"`
	Units         int64         `json:"units"`
	CostedUnits   int64         `json:"costedUnits"`
	Revenue       int64         `json:"revenue"`
	CostedRevenue int64         `json:"costedRevenue"`
	Uncosted      []UncostedSKU `json:"uncosted"`
}

// UncostedSKU is a SKU that sold in the period without a unit cost.
type UncostedSKU struct {
	SKU     string `ch:"sku" json:"sku"`
	Units   int64  `ch:"units" json:"units"`
	Revenue int64  `ch:"revenue" json:"revenue"`
}

// CostCoverage reads how much of the period's sales carry a unit cost,
// with up to limit best-selling SKUs that do not.
func (c *ClickHouse) CostCoverage(ctx context.Context, siteID uint32, period Period, limit int) (CostCoverage, error) {
	coverage := CostCoverage{Period: period, Uncosted: []UncostedSKU{}}
	args := []any{period.timezone(), siteID, period.start(), period.end(), siteID}

	err := parallel(ctx,
		func(ctx context.Context) error {
			return c.conn.QueryRow(ctx, `
				SELECT sum(units), sumIf(units, costed), sum(revenue), sumIf(revenue, costed)
				FROM (`+catalog.CostedSales+`)`, args...).
				Scan(&coverage.Units, &coverage.CostedUnits, &coverage.Revenue, &coverage.CostedRevenue)
		},
		func(ctx context.Context) error {
			return c.conn.Select(ctx, &coverage.Uncosted, `
				SELECT sku, sum(units) AS units, sum(revenue) AS revenue
				FROM (`+catalog.CostedSales+`)
				WHERE NOT costed
				GROUP BY sku
				ORDER BY revenue DESC, units DESC, sku
				LIMIT ?`, append(args, limit)...)
		},
	)

	return coverage, err
}
