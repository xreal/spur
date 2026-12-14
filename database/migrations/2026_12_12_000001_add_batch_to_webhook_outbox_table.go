package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A flush claims its rows under a batch id before it writes them, so a retry
// resends the very same block under the same ClickHouse deduplication token.
func addBatchToWebhookOutboxTable(ctx context.Context) error {
	return schema.Alter(ctx, "webhook_outbox", func(table *schema.Blueprint) {
		table.String("batch").Length(36).Nullable()
		table.Index("batch")
	})
}
