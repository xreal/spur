package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A silenced alert stays quiet until silenced_until: it neither escalates
// nor recovers aloud, so maintenance or a false alarm costs one click.
func addSilencedUntilToAlerts(ctx context.Context) error {
	return schema.Alter(ctx, "alerts", func(table *schema.Blueprint) {
		table.Timestamp("silenced_until").Nullable()
	})
}
