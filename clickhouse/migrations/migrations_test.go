package migrations_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"app/clickhouse/chtest"
	"app/clickhouse/migrations"
)

func TestMigrationsRunInVersionOrderAndEachHasStatements(t *testing.T) {
	previous := ""
	for _, migration := range migrations.All() {
		if migration.Version <= previous {
			t.Errorf("%s does not come after %s", migration.File, previous)
		}
		if len(migration.Statements()) == 0 {
			t.Errorf("%s has no statements", migration.File)
		}
		previous = migration.Version
	}
}

func TestMigratingCreatesTheDatabaseAndAppliesEachMigrationOnce(t *testing.T) {
	dbURL := missingDatabase(t)

	migrator := connect(t, dbURL)
	pending, err := migrator.Pending(t.Context())
	must(t, err)
	if len(pending) != len(migrations.All()) {
		t.Fatalf("a new database lacks %d migrations, want all %d", len(pending), len(migrations.All()))
	}
	for _, migration := range pending {
		must(t, migrator.Apply(t.Context(), migration))
	}

	again := connect(t, dbURL)
	pending, err = again.Pending(t.Context())
	must(t, err)
	if len(pending) != 0 {
		t.Errorf("%d migrations pending after migrating, want none", len(pending))
	}
	statuses, err := again.Status(t.Context())
	must(t, err)
	for _, status := range statuses {
		if !status.Applied() || status.Baseline {
			t.Errorf("%s: applied %v, baseline %v; want applied by running it", status.File, status.Applied(), status.Baseline)
		}
	}
}

// Before the ledger, the files ran by ClickHouse's initdb or by hand, so
// each step of that history must be told apart and baselined exactly.
func TestADatabaseWithoutLedgerIsRefusedUntilItsExactBaselineIsRecorded(t *testing.T) {
	dbURL, conn := chtest.Empty(t)
	migrator := connect(t, dbURL)

	for _, migration := range migrations.All() {
		for _, statement := range migration.Statements() {
			must(t, conn.Exec(t.Context(), statement))
		}

		_, err := migrator.Pending(t.Context())
		unrecorded, ok := errors.AsType[*migrations.UnrecordedError](err)
		if !ok || unrecorded.Version != migration.Version {
			t.Fatalf("after %s by hand: err = %v, want it refused as up to %s", migration.File, err, migration.Version)
		}
	}

	last := migrations.All()[len(migrations.All())-1]
	if _, err := migrator.Baseline(t.Context(), "017"); err == nil {
		t.Error("a baseline older than the tables should be refused: it would run migrations again")
	}
	recorded, err := migrator.Baseline(t.Context(), last.Version)
	must(t, err)
	if len(recorded) != len(migrations.All()) {
		t.Errorf("recorded %d migrations, want all %d", len(recorded), len(migrations.All()))
	}

	pending, err := migrator.Pending(t.Context())
	must(t, err)
	if len(pending) != 0 {
		t.Errorf("%d migrations pending after the baseline, want none", len(pending))
	}
}

func connect(t *testing.T, dbURL string) *migrations.Migrator {
	t.Helper()
	migrator, err := migrations.Connect(t.Context(), dbURL)
	must(t, err)
	t.Cleanup(func() { _ = migrator.Close() })

	return migrator
}

// missingDatabase names a database that does not exist yet, beside an empty
// one, and drops it when the test ends.
func missingDatabase(t *testing.T) string {
	t.Helper()
	dbURL, conn := chtest.Empty(t)
	u, err := url.Parse(dbURL)
	must(t, err)
	u.Path += "_new"
	t.Cleanup(func() { _ = conn.Exec(context.Background(), "DROP DATABASE IF EXISTS "+u.Path[1:]) })

	return u.String()
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
