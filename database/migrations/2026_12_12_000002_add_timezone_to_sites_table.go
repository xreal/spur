package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A site's reports start their days at midnight in its zone, an IANA name
// such as Europe/Berlin.
func addTimezoneToSitesTable(ctx context.Context) error {
	return schema.Alter(ctx, "sites", func(table *schema.Blueprint) {
		table.String("timezone").Length(64).Default("UTC")
	})
}
