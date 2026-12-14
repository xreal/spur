package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// An API key belongs to one user and sees exactly the sites they do. Only
// the SHA-256 of its token is kept, so a leaked database leaks no working
// key, and the hash is what a request is looked up by.
func createAPIKeysTable(ctx context.Context) error {
	return schema.Create(ctx, "api_keys", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name").Length(64)
		table.String("token_hash").Length(64).Unique()
		table.Timestamp("last_used_at").Nullable()
		table.Timestamp("expires_at").Nullable()
		table.Timestamps()
		table.Index("user_id", "id")
	})
}
