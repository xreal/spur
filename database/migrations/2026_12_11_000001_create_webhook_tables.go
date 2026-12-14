package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Order webhooks are deduplicated here, in one transaction with the outbox
// row, so the append-only order_ledger in ClickHouse books each delivery once.
func createWebhookTables(ctx context.Context) error {
	err := schema.Create(ctx, "webhook_endpoints", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("provider").Length(32)
		table.Text("secret").Nullable()
		table.String("jwks_url").Length(2048).Nullable()
		table.Timestamps()
		table.Unique("site_id", "provider")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "webhook_seen", func(table *schema.Blueprint) {
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("event_id")
		table.Timestamp("seen_at")
		table.Primary("site_id", "event_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "webhook_outbox", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("event_id")
		table.JSON("entries")
		table.SmallInteger("attempts").Default(0)
		table.Timestamp("created_at")
		table.Timestamp("flushed_at").Nullable()
		table.Unique("site_id", "event_id")
		table.Index("flushed_at", "id")
	})
}
