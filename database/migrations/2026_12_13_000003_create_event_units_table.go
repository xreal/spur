package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// What a custom event's value measures is the merchant's to say, once per
// site and event, so every board prints it the same way.
func createEventUnitsTable(ctx context.Context) error {
	return schema.Create(ctx, "event_units", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("event").Length(64)
		table.String("unit").Length(16)
		table.Timestamps()
		table.Unique("site_id", "event")
	})
}
