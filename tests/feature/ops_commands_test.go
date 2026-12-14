package feature_test

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/clickhouse/chtest"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestStatsStillReportsTheAppWhenClickHouseIsDown(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User)

	client.Command("stats").AssertSuccessful().
		AssertOutputContains("version=dev\nsites=0\nusers=1\nevents_today=\nlast_event_at=\nclickhouse=down\n")
}

func TestStatsCountsTodaysEventsFromClickHouse(t *testing.T) {
	dbURL, conn := chtest.Database(t)
	must(t, conn.Exec(t.Context(), "INSERT INTO events (site_id, timestamp, event_name) VALUES (1, '2026-12-14 09:30:00', 'page_view'), (1, '2026-12-13 23:59:00', 'page_view')"))
	client := tests.New(t, laraveltest.Env(map[string]string{"CLICKHOUSE_URL": dbURL}))
	client.TravelTo(time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC))

	client.Command("stats").AssertSuccessful().
		AssertOutputContains("events_today=1\nlast_event_at=2026-12-14T09:30:00Z\nclickhouse=up\n")
}

func TestClickHouseMigrateAppliesEachMigrationOnce(t *testing.T) {
	dbURL, _ := chtest.Empty(t)
	client := tests.New(t, laraveltest.Env(map[string]string{"CLICKHOUSE_URL": dbURL}))

	client.Command("clickhouse:migrate").AssertSuccessful().AssertErrorOutputContains("Migrated 018_custom_datasets.sql.")
	client.Command("clickhouse:migrate").AssertSuccessful().AssertErrorOutputContains("Nothing to migrate.")
	client.Command("clickhouse:migrate --status").AssertSuccessful().AssertOutputContains("018_custom_datasets.sql").AssertOutputMissing("Pending")
}

func TestUserPasswordSetsANewPasswordThatSignsIn(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User, func(u *models.User) { u.Email = "ada@shop.test" })

	client.Command("user:password ada@shop.test --password=short").AssertFailed()
	client.Command("user:password nobody@shop.test --password=analytical").AssertFailed()
	client.Command("user:password Ada@Shop.test",
		laraveltest.Answer("Choose a new password (at least 8 characters)", "analytical"),
	).AssertSuccessful()

	client.Post("/login", credentials(user, "password")).AssertGuest()
	client.Post("/login", credentials(user, "analytical")).AssertAuthenticatedAs(&user)
}

// The test database lives in a transaction, where SQLite cannot VACUUM, so
// this one runs against a database file of its own.
func TestDBSnapshotWritesAConsistentCopyAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_ENV":           "testing",
		"DATABASE_URL":      "sqlite:" + filepath.Join(dir, "database.sqlite"),
		"CLICKHOUSE_URL":    "clickhouse://127.0.0.1:1/default",
		"OTEL_SDK_DISABLED": "true",
		"QUEUE_CONNECTION":  "sync",
	}))
	client.Command("migrate --force").AssertSuccessful()
	client.Create(factories.User)
	snapshot := filepath.Join(dir, "backups", "today.sqlite")

	client.Command("db:snapshot " + snapshot).AssertSuccessful()
	client.Command("db:snapshot " + snapshot).AssertFailed().AssertErrorOutputContains("already exists")

	copied, err := sql.Open("sqlite", snapshot)
	must(t, err)
	defer copied.Close()
	var users int
	must(t, copied.QueryRow("select count(*) from users").Scan(&users))
	if users != 1 {
		t.Errorf("the snapshot holds %d users, want 1", users)
	}
}
