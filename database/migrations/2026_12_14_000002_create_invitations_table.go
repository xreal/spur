package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// An invitation lets one email address join an organization in a role. It
// is accepted once; withdrawing it deletes the row. Its inviter may leave
// the team before it is accepted.
func createInvitationsTable(ctx context.Context) error {
	return schema.Create(ctx, "invitations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("organization_id").Constrained().CascadeOnDelete()
		table.String("email")
		table.String("role").Length(16)
		table.ForeignID("invited_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("expires_at")
		table.Timestamp("accepted_at").Nullable()
		table.Timestamps()
		table.Index("organization_id", "email")
	})
}
