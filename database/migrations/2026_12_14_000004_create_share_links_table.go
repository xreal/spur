package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// A share link opens some screens of one site to whoever holds its token.
// The token stays readable, unlike an API key's, because admins copy the
// link again later; it grants reading those screens and nothing else.
func createShareLinksTable(ctx context.Context) error {
	return schema.Create(ctx, "share_links", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("token").Length(64).Unique()
		table.JSON("screens")
		table.Timestamp("expires_at").Nullable()
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()
		table.Index("site_id", "id")
	})
}
