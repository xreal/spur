package geo

import (
	"cmp"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"
)

// DB-IP publishes its free Lite databases (CC BY 4.0, no account) monthly.
const DBIPURL = "https://download.db-ip.com/free/dbip-%s-lite-%s.mmdb.gz"

// Downloader keeps DB-IP Lite files current. It is optional: Spur
// never needs outbound network access to ingest events.
type Downloader struct {
	Client  *http.Client
	BaseURL string // a pattern like DBIPURL, the default; tests point it elsewhere
	MaxAge  time.Duration
}

// Run refreshes both files at start and then daily, downloading only when
// a file is missing or older than MaxAge.
func (d Downloader) Run(ctx context.Context, cityPath, asnPath string) {
	for {
		for edition, path := range map[string]string{"city": cityPath, "asn": asnPath} {
			if path == "" || !d.stale(path) {
				continue
			}
			if err := d.Download(ctx, edition, path, time.Now()); err != nil {
				slog.Warn("geoip: download failed", "edition", edition, "err", err)
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}

func (d Downloader) stale(path string) bool {
	info, err := os.Stat(path)
	return err != nil || time.Since(info.ModTime()) > d.MaxAge
}

// Download fetches this month's edition (falling back to last month's in
// the first days of a month), verifies it opens, and renames it over path.
func (d Downloader) Download(ctx context.Context, edition, path string, now time.Time) error {
	var err error
	for _, month := range []time.Time{now, now.AddDate(0, -1, 0)} {
		url := fmt.Sprintf(cmp.Or(d.BaseURL, DBIPURL), edition, month.UTC().Format("2006-01"))
		if err = d.fetch(ctx, url, path); err == nil {
			slog.Info("geoip: database downloaded", "edition", edition, "url", url)
			return nil
		}
	}

	return err
}

func (d Downloader) fetch(ctx context.Context, url, path string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	response, err := d.Client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("geoip: %s answered %s", url, response.Status)
	}

	unzipped, err := gzip.NewReader(response.Body)
	if err != nil {
		return fmt.Errorf("geoip: %s: %w", url, err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".geoip-*.mmdb")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())

	if _, err := io.Copy(temp, unzipped); err != nil {
		temp.Close()
		return fmt.Errorf("geoip: %s: %w", url, err)
	}
	if err := temp.Close(); err != nil {
		return err
	}

	check, err := maxminddb.Open(temp.Name())
	if err != nil {
		return fmt.Errorf("geoip: %s is not a valid database: %w", url, err)
	}
	_ = check.Close()

	return os.Rename(temp.Name(), path)
}
