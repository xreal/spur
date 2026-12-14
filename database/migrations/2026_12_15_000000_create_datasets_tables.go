package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A merchant's imported figures live here as they are now, one row per
// day, channel and key. Every import changes them in one transaction with
// an outbox row holding the differences, which the flusher sends to
// ClickHouse's dataset_values as signed deltas, so ClickHouse always sums
// to exactly what this table holds.
func createDatasetsTables(ctx context.Context) error {
	err := schema.Create(ctx, "dataset_rows", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("dataset").Length(16)
		table.Date("day")
		table.String("channel").Length(32).Default("")
		table.String("key").Length(128).Default("")
		table.BigInteger("value")
		table.Timestamp("updated_at")
		table.Unique("site_id", "dataset", "day", "channel", "key")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "dataset_imports", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("dataset").Length(16)
		table.ForeignID("user_id").Nullable().References("users").NullOnDelete()
		table.String("source").Length(16)
		table.String("name").Length(255).Default("")
		table.Integer("lines")
		table.Integer("changed")
		table.Date("first_day").Nullable()
		table.Date("last_day").Nullable()
		table.Timestamp("created_at")
		table.Index("site_id", "dataset", "id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "dataset_outbox", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.ForeignID("import_id").References("dataset_imports").CascadeOnDelete()
		table.JSON("deltas")
		table.String("batch").Length(36).Nullable()
		table.SmallInteger("attempts").Default(0)
		table.Timestamp("created_at")
		table.Timestamp("flushed_at").Nullable()
		table.Index("flushed_at", "id")
		table.Index("batch")
	})
}
