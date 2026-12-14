package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Add missing indexes for hot relational lookups: member site resolution on
// every admin request, webhook last-delivery and pruning, and pending outbox
// counts on Health.
func addPerformanceIndexes(ctx context.Context) error {
	if err := schema.Alter(ctx, "sites", func(table *schema.Blueprint) {
		table.Index("organization_id")
	}); err != nil {
		return err
	}

	if err := schema.Alter(ctx, "webhook_seen", func(table *schema.Blueprint) {
		table.Index("site_id", "seen_at")
		table.Index("seen_at")
	}); err != nil {
		return err
	}

	return schema.Alter(ctx, "webhook_outbox", func(table *schema.Blueprint) {
		table.Index("site_id", "flushed_at")
	})
}
