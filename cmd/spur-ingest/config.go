package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"app/ingest"
)

// config is the ingest binary's environment, read once at startup.
type config struct {
	Addr          string
	DatabaseURL   string
	StaticSites   string
	SiteRefresh   time.Duration
	ClickHouseURL string

	Shards        int
	QueueDepth    int
	FlushRows     int
	FlushInterval time.Duration
	WALDir        string
	WALMaxBytes   int64

	Secret         string
	EdgeSecret     string
	EdgeRequired   bool
	EdgeWindow     time.Duration
	TrustedProxies string
	Rate           ingest.Rate
	BotScoreFloor  int
	BlockedASNs    []uint32

	GeoIPCity     string
	GeoIPASN      string
	GeoIPDownload bool
}

func loadConfig() (config, error) {
	r := envReader{}
	c := config{
		Addr:          r.string("INGEST_ADDR", "127.0.0.1:8088"),
		DatabaseURL:   r.string("DATABASE_URL", "sqlite:storage/database.sqlite"),
		StaticSites:   r.string("INGEST_SITES", ""),
		SiteRefresh:   r.duration("INGEST_SITE_REFRESH", 30*time.Second),
		ClickHouseURL: r.string("CLICKHOUSE_URL", "clickhouse://default:local@127.0.0.1:9000/default"),

		Shards:        r.int("INGEST_SHARDS", runtime.GOMAXPROCS(0)),
		QueueDepth:    r.int("INGEST_QUEUE_DEPTH", 4096),
		FlushRows:     r.int("INGEST_FLUSH_ROWS", 10_000),
		FlushInterval: r.duration("INGEST_FLUSH_INTERVAL", time.Second),
		WALDir:        r.string("INGEST_WAL_DIR", "storage/wal"),
		WALMaxBytes:   int64(r.int("INGEST_WAL_MAX_MB", 1024)) << 20,

		// APP_KEY keeps Tier 2 visitor ids stable without extra setup.
		Secret:         cmp.Or(r.string("INGEST_SECRET", ""), r.string("APP_KEY", "")),
		EdgeSecret:     r.string("INGEST_EDGE_SECRET", ""),
		EdgeRequired:   r.bool("INGEST_EDGE_REQUIRED", false),
		EdgeWindow:     r.duration("INGEST_EDGE_WINDOW", time.Minute),
		TrustedProxies: r.string("INGEST_TRUSTED_PROXIES", ""),
		Rate: ingest.Rate{
			Events: float64(r.int("INGEST_SITE_RATE", 25_000)),
			Burst:  r.int("INGEST_SITE_BURST", 250_000),
		},
		BotScoreFloor: r.int("INGEST_BOT_SCORE_FLOOR", ingest.BotScoreFloor),
		BlockedASNs:   r.asns("INGEST_BLOCK_ASNS"),

		GeoIPCity:     r.string("GEOIP_CITY", "storage/geoip/dbip-city-lite.mmdb"),
		GeoIPASN:      r.string("GEOIP_ASN", "storage/geoip/dbip-asn-lite.mmdb"),
		GeoIPDownload: r.bool("GEOIP_DOWNLOAD", false),
	}
	if r.err == nil && c.EdgeRequired && c.EdgeSecret == "" {
		// Failing open here would accept exactly the traffic the operator
		// meant to refuse.
		r.err = errors.New("INGEST_EDGE_REQUIRED=true needs INGEST_EDGE_SECRET")
	}

	return c, r.err
}

// envReader collects the first malformed variable instead of failing on
// each read.
type envReader struct {
	err error
}

func (r *envReader) string(key, fallback string) string {
	return cmp.Or(strings.TrimSpace(os.Getenv(key)), fallback)
}

func (r *envReader) int(key string, fallback int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		r.fail(key, raw)
	}

	return n
}

func (r *envReader) bool(key string, fallback bool) bool {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		r.fail(key, raw)
	}

	return b
}

func (r *envReader) duration(key string, fallback time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		r.fail(key, raw)
	}

	return d
}

func (r *envReader) asns(key string) []uint32 {
	var asns []uint32
	for field := range strings.SplitSeq(os.Getenv(key), ",") {
		if field = strings.TrimSpace(field); field == "" {
			continue
		}
		n, err := strconv.ParseUint(field, 10, 32)
		if err != nil {
			r.fail(key, field)
			continue
		}
		asns = append(asns, uint32(n))
	}

	return asns
}

func (r *envReader) fail(key, value string) {
	if r.err == nil {
		r.err = fmt.Errorf("%s=%q is not valid", key, value)
	}
}
