// Package geo resolves visitor locations from local DB-IP Lite files and
// keeps those files current. It never needs the network to answer a lookup.
package geo

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/netip"
	"os"
	"sync/atomic"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"
)

// Location is what Spur keeps about where a visitor is: never coordinates,
// postal codes or anything finer than a city.
type Location struct {
	Country string // ISO 3166-1 alpha-2
	Region  string
	City    string
	ASN     uint32
	ASOrg   string
}

// DB resolves locations from memory-mapped DB-IP Lite (or MaxMind
// GeoLite2) files. Either file may be missing: lookups then come back
// empty, which keeps development setups working without a download.
type DB struct {
	city, asn file
}

type file struct {
	path    string
	reader  atomic.Pointer[maxminddb.Reader]
	version atomic.Pointer[fileVersion]
}

type fileVersion struct {
	modified time.Time
	size     int64
}

func New(cityPath, asnPath string) *DB {
	db := &DB{city: file{path: cityPath}, asn: file{path: asnPath}}
	db.city.reload()
	db.asn.reload()

	return db
}

func (db *DB) Lookup(ip netip.Addr) Location {
	var loc Location
	if city := db.city.reader.Load(); city != nil {
		result := city.Lookup(ip)
		_ = result.DecodePath(&loc.Country, "country", "iso_code")
		_ = result.DecodePath(&loc.Region, "subdivisions", 0, "names", "en")
		_ = result.DecodePath(&loc.City, "city", "names", "en")
	}
	if asn := db.asn.reader.Load(); asn != nil {
		result := asn.Lookup(ip)
		var number uint64
		_ = result.DecodePath(&number, "autonomous_system_number")
		_ = result.DecodePath(&loc.ASOrg, "autonomous_system_organization")
		loc.ASN = uint32(number)
	}

	return loc
}

// Watch reopens a database file when it is replaced. Updates must swap the
// file atomically (write elsewhere, then rename): the reader memory-maps
// it, and rewriting a mapped file in place corrupts live lookups.
func (db *DB) Watch(ctx context.Context, every time.Duration) {
	// NewTicker, not time.Tick: it panics on a non-positive interval
	// instead of returning a channel that never fires.
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			db.city.reload()
			db.asn.reload()
		}
	}
}

// readerGrace outlives any lookup still running on a replaced reader, so
// unmapping it can never pull memory out from under one.
const readerGrace = time.Minute

func (f *file) reload() {
	if f.path == "" {
		return
	}

	info, err := os.Stat(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		slog.Warn("geoip: stat failed", "path", f.path, "err", err)
		return
	}

	version := &fileVersion{modified: info.ModTime(), size: info.Size()}
	if current := f.version.Load(); current != nil && *current == *version {
		return
	}

	reader, err := maxminddb.Open(f.path)
	if err != nil {
		slog.Warn("geoip: cannot open database; keeping the previous one", "path", f.path, "err", err)
		return
	}

	f.version.Store(version)
	if old := f.reader.Swap(reader); old != nil {
		time.AfterFunc(readerGrace, func() { _ = old.Close() })
	}
	slog.Info("geoip: database loaded", "path", f.path, "type", reader.Metadata.DatabaseType)
}
