package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"app/ingest"
)

// The SQL drivers live here, not in package ingest: the collector only ever
// sees a SiteSource.

// openSiteDatabase opens the app database read-only through database/sql,
// never through the framework. It accepts the app's DATABASE_URL forms:
// "sqlite:path/to/file.sqlite" and "postgres://...".
func openSiteDatabase(url string) (*sql.DB, error) {
	driver, dsn, err := siteDSN(url)
	if err != nil {
		return nil, err
	}

	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	return db, nil
}

func siteDSN(url string) (driver, dsn string, err error) {
	switch {
	case strings.HasPrefix(url, "sqlite:"):
		path := strings.TrimPrefix(strings.TrimPrefix(url, "sqlite:"), "//")
		return "sqlite", "file:" + path + "?mode=ro&_pragma=busy_timeout(2000)", nil
	case strings.HasPrefix(url, "postgres://"), strings.HasPrefix(url, "postgresql://"):
		return "pgx", url, nil
	default:
		return "", "", fmt.Errorf("unsupported DATABASE_URL scheme in %q", strings.SplitN(url, ":", 2)[0])
	}
}

// databaseSites loads the sites table.
func databaseSites(db *sql.DB) ingest.SiteSource {
	return func(ctx context.Context) ([]ingest.Site, error) {
		rows, err := db.QueryContext(ctx, `SELECT id, public_key, domain, consent_mode, currency, environment FROM sites`)
		if err != nil {
			return nil, fmt.Errorf("load sites: %w", err)
		}
		defer rows.Close()

		var sites []ingest.Site
		for rows.Next() {
			var site ingest.Site
			if err := rows.Scan(&site.ID, &site.Key, &site.Domain, &site.Consent, &site.Currency, &site.Environment); err != nil {
				return nil, fmt.Errorf("scan site: %w", err)
			}
			sites = append(sites, site)
		}

		return sites, rows.Err()
	}
}
