package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// A monitor is checked when next_check_at has passed, so the scheduler
// finds due monitors without date arithmetic in SQL. Incidents open only
// after a confirmed failure and close on the next passing check.
func createMonitorsTables(ctx context.Context) error {
	err := schema.Create(ctx, "monitors", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.String("name").Length(64)
		table.String("url").Length(2048)
		table.String("method").Length(8).Default("GET")
		table.SmallInteger("expected_status").Default(0)
		table.String("keyword").Length(128).Default("")
		table.Integer("interval_seconds").Default(60)
		table.Integer("timeout_ms").Default(10000)
		table.Boolean("enabled").Default(true)
		table.String("status").Length(16).Default("pending")
		table.Integer("consecutive_failures").Default(0)
		table.Timestamp("last_checked_at").Nullable()
		table.Timestamp("next_check_at")
		table.Integer("last_latency_ms").Nullable()
		table.SmallInteger("last_status_code").Nullable()
		table.Timestamp("tls_expires_at").Nullable()
		table.Timestamps()
		table.Index("enabled", "next_check_at")
		table.Index("site_id", "id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "monitor_incidents", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("site_id").Constrained().CascadeOnDelete()
		table.ForeignID("monitor_id").Constrained().CascadeOnDelete()
		table.Timestamp("started_at")
		table.Timestamp("resolved_at").Nullable()
		table.String("cause").Length(16)
		table.SmallInteger("status_code").Nullable()
		table.String("detail").Length(255)
		table.Timestamp("notified_at").Nullable()
		table.Timestamps()
		table.Index("site_id", "started_at")
	})
	if err != nil {
		return err
	}

	// A monitor has at most one open incident, even if two scheduler runs
	// ever settle it at once. SQLite and Postgres both index partially.
	_, err = db.Exec(ctx, "create unique index monitor_incidents_one_open on monitor_incidents (monitor_id) where resolved_at is null")

	return err
}
