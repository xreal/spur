package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Keys read by default. One that may import a site's own figures says so
// when it is made, and only works for sites its owner manages.
func addCanImportToAPIKeysTable(ctx context.Context) error {
	return schema.Alter(ctx, "api_keys", func(table *schema.Blueprint) {
		table.Boolean("can_import").Default(false)
	})
}
