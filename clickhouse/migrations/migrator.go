package migrations

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// Migrator applies the migrations to one ClickHouse database and records
// each it finished in the database's schema_migrations table.
type Migrator struct {
	conn     driver.Conn
	database string
}

// Status is a migration with what the ledger knows of it.
type Status struct {
	Migration
	AppliedAt time.Time
	Baseline  bool
}

func (s Status) Applied() bool {
	return !s.AppliedAt.IsZero()
}

// UnrecordedError refuses to migrate a database whose tables predate the
// ledger: running 001 again would repeat its backfills.
type UnrecordedError struct {
	Database string
	Version  string
}

func (e *UnrecordedError) Error() string {
	return fmt.Sprintf("clickhouse: %s holds the tables of migrations up to %s but no record of them", e.Database, e.Version)
}

// A migration such as 016 copies all history in one statement, so the
// client waits as long as ClickHouse works; Ctrl+C still cancels it...
const noReadTimeout = 7 * 24 * time.Hour

// Connect creates the database of url and its ledger when they are missing.
func Connect(ctx context.Context, url string) (*Migrator, error) {
	options, err := clickhouse.ParseDSN(url)
	if err != nil {
		return nil, err
	}
	options.ReadTimeout = noReadTimeout
	database := cmp.Or(options.Auth.Database, "default")

	if err := createDatabase(ctx, *options, database); err != nil {
		return nil, err
	}
	conn, err := clickhouse.Open(options)
	if err != nil {
		return nil, err
	}
	m := &Migrator{conn: conn, database: database}
	if err := m.createLedger(ctx); err != nil {
		_ = conn.Close()

		return nil, err
	}

	return m, nil
}

func (m *Migrator) Close() error {
	return m.conn.Close()
}

// Status lists every migration, applied or not, in order.
func (m *Migrator) Status(ctx context.Context) ([]Status, error) {
	ledger, err := m.ledger(ctx)
	if err != nil {
		return nil, err
	}

	statuses := make([]Status, len(All()))
	for i, migration := range All() {
		statuses[i] = ledger[migration.Version]
		statuses[i].Migration = migration
	}

	return statuses, nil
}

// Pending returns the migrations still to apply, in order. It refuses with
// an [*UnrecordedError] when the schema exists without a ledger.
func (m *Migrator) Pending(ctx context.Context) ([]Migration, error) {
	ledger, err := m.ledger(ctx)
	if err != nil {
		return nil, err
	}
	if len(ledger) == 0 {
		version, err := m.schemaVersion(ctx)
		if err != nil {
			return nil, err
		}
		if version != "" {
			return nil, &UnrecordedError{Database: m.database, Version: version}
		}
	}

	var pending []Migration
	for _, migration := range All() {
		if _, applied := ledger[migration.Version]; !applied {
			pending = append(pending, migration)
		}
	}

	return pending, nil
}

// Apply runs the migration's statements in order and records it once the
// last one succeeded. A failure names the statement; the ones before it
// have run and stay.
func (m *Migrator) Apply(ctx context.Context, migration Migration) error {
	statements := migration.Statements()
	for i, statement := range statements {
		if err := m.conn.Exec(ctx, statement); err != nil {
			return fmt.Errorf("clickhouse: %s failed at statement %d of %d: %w\n\n%s", migration.File, i+1, len(statements), err, statement)
		}
	}

	return m.record(ctx, migration, false)
}

// Baseline records every migration up to version as applied without
// running it, for a schema the old initdb mounts created. The version must
// be the one the tables show: an older one would run migrations again, a
// newer one would skip them.
func (m *Migrator) Baseline(ctx context.Context, version string) ([]Migration, error) {
	last, ok := Find(version)
	if !ok {
		return nil, fmt.Errorf("clickhouse: there is no migration %s; they run from %s to %s", version, All()[0].Version, All()[len(All())-1].Version)
	}
	found, err := m.schemaVersion(ctx)
	if err != nil {
		return nil, err
	}
	if found != last.Version {
		return nil, fmt.Errorf("clickhouse: %s holds the tables of migrations up to %s, not %s", m.database, cmp.Or(found, "none"), last.Version)
	}
	ledger, err := m.ledger(ctx)
	if err != nil {
		return nil, err
	}

	var recorded []Migration
	for _, migration := range All() {
		if migration.Version > last.Version {
			break
		}
		if _, applied := ledger[migration.Version]; applied {
			continue
		}
		if err := m.record(ctx, migration, true); err != nil {
			return recorded, err
		}
		recorded = append(recorded, migration)
	}

	return recorded, nil
}

func createDatabase(ctx context.Context, options clickhouse.Options, database string) error {
	options.Auth.Database = ""
	server, err := clickhouse.Open(&options)
	if err != nil {
		return err
	}
	defer server.Close()

	return server.Exec(ctx, "CREATE DATABASE IF NOT EXISTS "+quote(database))
}

func quote(identifier string) string {
	return "`" + strings.ReplaceAll(identifier, "`", "\\`") + "`"
}

func (m *Migrator) createLedger(ctx context.Context) error {
	return m.conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations
		(
			version    String,
			file       String,
			baseline   Bool,
			applied_at DateTime('UTC') DEFAULT now()
		)
		ENGINE = MergeTree
		ORDER BY version`)
}

func (m *Migrator) ledger(ctx context.Context) (map[string]Status, error) {
	var rows []struct {
		Version   string    `ch:"version"`
		Baseline  bool      `ch:"baseline"`
		AppliedAt time.Time `ch:"applied_at"`
	}
	if err := m.conn.Select(ctx, &rows, "SELECT version, baseline, applied_at FROM schema_migrations"); err != nil {
		return nil, err
	}

	ledger := make(map[string]Status, len(rows))
	for _, row := range rows {
		ledger[row.Version] = Status{AppliedAt: row.AppliedAt, Baseline: row.Baseline}
	}

	return ledger, nil
}

func (m *Migrator) record(ctx context.Context, migration Migration, baseline bool) error {
	return m.conn.Exec(ctx, "INSERT INTO schema_migrations (version, file, baseline) VALUES (?, ?, ?)",
		migration.Version, migration.File, baseline)
}
