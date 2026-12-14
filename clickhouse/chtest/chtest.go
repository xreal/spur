// Package chtest gives tests a throwaway ClickHouse database migrated the
// way `clickhouse:migrate` migrates production.
package chtest

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"app/clickhouse/migrations"
)

// Database needs SPUR_TEST_CLICKHOUSE_URL, e.g.
// clickhouse://default:local@127.0.0.1:9000/default, and skips the test
// without it. It returns the new database's URL and a connection to it.
func Database(t testing.TB) (string, driver.Conn) {
	t.Helper()
	dbURL, conn := Empty(t)

	migrator, err := migrations.Connect(t.Context(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer migrator.Close()
	pending, err := migrator.Pending(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, migration := range pending {
		if err := migrator.Apply(t.Context(), migration); err != nil {
			t.Fatal(err)
		}
	}

	return dbURL, conn
}

// Empty is a database without any table, dropped when the test ends.
func Empty(t testing.TB) (string, driver.Conn) {
	t.Helper()
	base := os.Getenv("SPUR_TEST_CLICKHOUSE_URL")
	if base == "" {
		t.Skip("SPUR_TEST_CLICKHOUSE_URL is not set")
	}

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	password, _ := u.User.Password()
	name := fmt.Sprintf("spur_test_%d", time.Now().UnixNano())

	admin, err := clickhouse.Open(&clickhouse.Options{Addr: []string{u.Host}, Auth: clickhouse.Auth{Username: u.User.Username(), Password: password}})
	if err != nil {
		t.Fatal(err)
	}
	if err := admin.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name)
		_ = admin.Close()
	})

	conn, err := clickhouse.Open(&clickhouse.Options{Addr: []string{u.Host}, Auth: clickhouse.Auth{Database: name, Username: u.User.Username(), Password: password}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	u.Path = "/" + name
	return u.String(), conn
}
