package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// The servers behind a site and the windows their agents report. Like
// orders, windows wait in an outbox for ClickHouse: an agent forgets one
// once it is accepted, so accepting has to mean it is stored. The unique
// key makes a window that arrives twice count once.
func createServersTables(ctx context.Context) error {
	err := schema.Create(ctx, "servers", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("name").Length(64)
		table.String("token_hash").Length(64).Unique()
		table.String("agent_version").Length(32).Default("")
		table.Timestamp("last_seen_at").Nullable()
		table.BigInteger("clock_offset_ms").Default(0)
		table.Boolean("reboot_required").Nullable()
		table.JSON("latest").Nullable()
		table.Timestamps()
		table.Unique("site_id", "name")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "server_outbox", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.ForeignID("server_id").Constrained().CascadeOnDelete()
		table.String("epoch").Length(36)
		table.BigInteger("seq")
		table.Timestamp("ended_at")
		table.JSON("reading")
		table.String("batch").Length(36).Nullable()
		table.SmallInteger("attempts").Default(0)
		table.Timestamp("created_at")
		table.Timestamp("flushed_at").Nullable()
		table.Unique("server_id", "epoch", "seq")
		table.Index("flushed_at", "id")
		table.Index("batch")
		table.Index("site_id", "ended_at")
		table.Index("created_at")
	})
}
