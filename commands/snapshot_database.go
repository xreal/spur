package commands

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
)

// SnapshotDatabase copies the SQLite database while the app keeps running.
// VACUUM INTO writes one consistent, compacted copy, which copying the file
// and its write-ahead log by hand cannot promise.
type SnapshotDatabase struct{}

func (*SnapshotDatabase) Name() string { return "db:snapshot" }

func (*SnapshotDatabase) Description() string {
	return "Write a consistent copy of the SQLite database, safe while the app runs"
}

func (*SnapshotDatabase) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "PATH", Description: "Where to write the copy; it must not exist yet", Required: true}}
}

func (*SnapshotDatabase) Run(ctx context.Context, out *console.Console) error {
	if db.From(ctx).Dialect() != db.SQLite {
		out.Error("db:snapshot copies SQLite databases only. Back up PostgreSQL with pg_dump.")

		return console.Exit(1)
	}
	path, err := filepath.Abs(out.Args[0])
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		out.Errorf("%s already exists. Choose a new path; a snapshot never overwrites a file.", path)

		return console.Exit(1)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}

	if _, err := db.Exec(ctx, "VACUUM INTO ?", path); err != nil {
		return err
	}
	out.Successf("Wrote %s.", path)

	return nil
}
