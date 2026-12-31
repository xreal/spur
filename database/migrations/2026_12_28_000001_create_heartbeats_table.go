package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A heartbeat is a cron job, queue or backup that calls Spur when it is
// done. Its token is the address it calls, so unlike a server's it is kept
// as it is, to be shown again.
func createHeartbeatsTable(ctx context.Context) error {
	return schema.Create(ctx, "heartbeats", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("name").Length(64)
		table.String("token").Length(32).Unique()
		table.Integer("every_minutes")
		table.Integer("grace_minutes")
		table.BigInteger("min_value").Nullable()
		table.BigInteger("max_value").Nullable()
		table.Timestamp("started_at").Nullable()
		table.Timestamp("last_ping_at").Nullable()
		table.Boolean("failed").Default(false)
		table.BigInteger("last_duration_ms").Nullable()
		table.BigInteger("last_value").Nullable()
		table.Timestamps()
		table.Index("site_id", "id")
	})
}
