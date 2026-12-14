package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// A board's layout belongs to the whole team when user_id is null and to
// one member otherwise. A saved view keeps a screen's filters and a period
// that stays relative ("the last 7 days") unless it names fixed days.
func createBoardsTables(ctx context.Context) error {
	err := schema.Create(ctx, "boards", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().CascadeOnDelete()
		table.String("name").Length(64)
		table.JSON("layout")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	// NULLs never collide in a unique index, so the team's board needs an
	// index of its own. SQLite and Postgres both index partially...
	for _, index := range []string{
		"create unique index boards_team on boards (site_id, name) where user_id is null",
		"create unique index boards_member on boards (site_id, user_id, name) where user_id is not null",
	} {
		if _, err := db.Exec(ctx, index); err != nil {
			return err
		}
	}

	return schema.Create(ctx, "saved_views", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name").Length(64)
		table.String("path").Length(32).Default("")
		table.String("query").Length(1024).Default("")
		table.SmallInteger("period_days").Nullable()
		table.Date("period_from").Nullable()
		table.Date("period_to").Nullable()
		table.Timestamps()
		table.Index("site_id", "user_id", "id")
	})
}
