// Package migrations holds Spur's ClickHouse schema as numbered SQL files,
// embedded into the binary, and applies the ones a database lacks. Tests
// build their databases from the same files, so the two never diverge.
package migrations

import (
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"sync"
)

//go:embed *.sql
var files embed.FS

// Migration is one SQL file, such as 016_query_and_storage_tuning.sql.
type Migration struct {
	Version string
	File    string
	SQL     string
}

// All returns every migration in the order they apply.
func All() []Migration {
	return all()
}

var all = sync.OnceValue(func() []Migration {
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		panic(err)
	}

	migrations := make([]Migration, len(names))
	for i, name := range names {
		version, _, ok := strings.Cut(name, "_")
		if !ok {
			panic(fmt.Sprintf("clickhouse migration %s: name it NNN_what_it_does.sql", name))
		}
		sql, err := files.ReadFile(name)
		if err != nil {
			panic(err)
		}
		migrations[i] = Migration{Version: version, File: name, SQL: string(sql)}
	}

	return migrations
})

// Find returns the migration of version, accepting 18 for 018.
func Find(version string) (Migration, bool) {
	for _, migration := range All() {
		if strings.TrimLeft(migration.Version, "0") == strings.TrimLeft(version, "0") {
			return migration, true
		}
	}

	return Migration{}, false
}

var comment = regexp.MustCompile(`(?m)^\s*--.*$`)

// Statements splits the file into the statements ClickHouse runs one at a
// time. Comments take whole lines and no literal holds a semicolon, so a
// plain split is enough...
func (m Migration) Statements() []string {
	var statements []string
	for statement := range strings.SplitSeq(comment.ReplaceAllString(m.SQL, ""), ";") {
		if statement = strings.TrimSpace(statement); statement != "" {
			statements = append(statements, statement)
		}
	}

	return statements
}
