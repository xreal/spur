package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Members are admins or plain members of their organization. Admins decide
// where a site's alerts go and how the team's overview looks; everyone who
// was a member before roles existed becomes an admin, so nobody loses what
// they could do.
//
// An alert is one condition of one subject (a monitor, or the whole shop)
// from the moment it fires until its recovery is announced. It is never
// open twice, so a lasting outage is one alert and one message.
func createAlertsTables(ctx context.Context) error {
	err := schema.Alter(ctx, "organization_user", func(table *schema.Blueprint) {
		table.String("role").Length(16).Default("member")
	})
	if err != nil {
		return err
	}
	if _, err := db.Table("organization_user").Update(ctx, db.Values{"role": "admin"}); err != nil {
		return err
	}

	err = schema.Alter(ctx, "sites", func(table *schema.Blueprint) {
		table.Date("digest_sent_on").Nullable()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "alert_channels", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("kind").Length(16)
		table.String("name").Length(64)
		table.Text("target")
		table.Text("secret").Nullable()
		table.Boolean("digest").Default(true)
		table.Timestamps()
		table.Index("site_id", "id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "alerts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("rule").Length(32)
		table.String("subject").Length(64).Default("")
		table.String("level").Length(16)
		table.JSON("facts")
		table.Timestamp("opened_at")
		table.Timestamp("cleared_at").Nullable()
		table.Timestamp("resolved_at").Nullable()
		table.Timestamps()
		table.Index("site_id", "opened_at")
	})
	if err != nil {
		return err
	}

	// SQLite and Postgres both index partially.
	if _, err := db.Exec(ctx, "create unique index alerts_one_open on alerts (site_id, rule, subject) where resolved_at is null"); err != nil {
		return err
	}

	// Alerts announce outages now; incidents only record them.
	return schema.Alter(ctx, "monitor_incidents", func(table *schema.Blueprint) {
		table.DropColumn("notified_at")
	})
}
