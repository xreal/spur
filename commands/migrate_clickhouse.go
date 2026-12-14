package commands

import (
	"context"
	"errors"
	"flag"

	"go.laravel.com/console"

	"app/clickhouse/migrations"
	"app/pkg/brand"
)

// MigrateClickHouse applies the ClickHouse migrations the database lacks,
// in order, and remembers each one it finished.
type MigrateClickHouse struct {
	status   bool
	baseline string
}

func (*MigrateClickHouse) Name() string { return "clickhouse:migrate" }

func (*MigrateClickHouse) Description() string { return "Apply pending ClickHouse migrations" }

func (c *MigrateClickHouse) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.status, "status", false, "List which migrations are applied and which are pending")
	flags.StringVar(&c.baseline, "baseline", "", "Record migrations up to this `version` as applied without running them, for a database created before migrations were recorded")
}

func (c *MigrateClickHouse) Run(ctx context.Context, out *console.Console) error {
	migrator, err := migrations.Connect(ctx, settings(ctx).ClickHouseURL)
	if err != nil {
		return err
	}
	defer migrator.Close()

	switch {
	case c.status:
		return showStatus(ctx, out, migrator)
	case c.baseline != "":
		return baseline(ctx, out, migrator, c.baseline)
	default:
		return migrate(ctx, out, migrator)
	}
}

func migrate(ctx context.Context, out *console.Console, migrator *migrations.Migrator) error {
	pending, err := migrator.Pending(ctx)
	if unrecorded, ok := errors.AsType[*migrations.UnrecordedError](err); ok {
		out.Errorf("ClickHouse database %s already holds the tables of migrations up to %s, but no record of them: it predates recorded migrations.", unrecorded.Database, unrecorded.Version)
		out.Errorf("Record them once with `%s clickhouse:migrate --baseline %s`, then migrate again.", brand.Slug, unrecorded.Version)

		return console.Exit(1)
	}
	if err != nil {
		return err
	}
	if len(pending) == 0 {
		out.Info("Nothing to migrate.")

		return nil
	}

	for _, migration := range pending {
		spinner := out.Spinner("Migrating " + migration.File + "...")
		if err := migrator.Apply(ctx, migration); err != nil {
			spinner.Fail("Couldn't migrate " + migration.File + ".")

			return err
		}
		spinner.Finish("Migrated " + migration.File + ".")
	}

	return nil
}

func showStatus(ctx context.Context, out *console.Console, migrator *migrations.Migrator) error {
	statuses, err := migrator.Status(ctx)
	if err != nil {
		return err
	}

	rows := make([][]string, len(statuses))
	for i, status := range statuses {
		rows[i] = []string{status.File, statusLabel(out, status), ""}
		if status.Applied() {
			rows[i][2] = status.AppliedAt.Format("2006-01-02 15:04:05")
		}
	}
	out.Table([]string{"Migration", "Status", "Applied at (UTC)"}, rows)

	return nil
}

func statusLabel(out *console.Console, status migrations.Status) string {
	switch {
	case status.Baseline:
		return out.Paint(console.Success, "Baseline")
	case status.Applied():
		return out.Paint(console.Success, "Applied")
	default:
		return out.Paint(console.Warning, "Pending")
	}
}

func baseline(ctx context.Context, out *console.Console, migrator *migrations.Migrator, version string) error {
	recorded, err := migrator.Baseline(ctx, version)
	if err != nil {
		out.Error(err.Error())

		return console.Exit(1)
	}
	if len(recorded) == 0 {
		out.Info("Every migration up to " + version + " is already recorded.")

		return nil
	}
	out.Successf("Recorded %s to %s as applied without running them.", recorded[0].File, recorded[len(recorded)-1].File)

	return nil
}
