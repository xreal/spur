package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A site counts the events of exactly one shop environment, so an OrbCart
// test environment can feed a demo site without polluting the live one.
func addEnvironmentToSitesTable(ctx context.Context) error {
	return schema.Alter(ctx, "sites", func(table *schema.Blueprint) {
		table.String("environment").Length(64).Default("live")
	})
}
