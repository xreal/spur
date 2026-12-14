package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"app/ingest"
	"app/ingest/geo"
	"app/ingest/sink"
	"app/pkg/brand"
	"app/pkg/release"
	"app/tracker"
)

func main() {
	if err := run(); err != nil {
		slog.Error(brand.Name+" ingest stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	_ = godotenv.Load()
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	background, cancel := context.WithCancel(context.Background())
	defer cancel()

	sites, err := openSites(ctx, cfg)
	if err != nil {
		return err
	}
	go sites.Run(background, cfg.SiteRefresh)

	clickhouse, err := sink.OpenClickHouse(ctx, cfg.ClickHouseURL, cfg.Shards+1)
	if err != nil {
		return err
	}
	defer clickhouse.Close()
	pingCtx, cancelPing := context.WithTimeout(ctx, 3*time.Second)
	err = clickhouse.Ping(pingCtx)
	cancelPing()
	if err != nil {
		slog.Warn("ClickHouse is not reachable yet; batches go to the WAL until it is", "err", err)
	}

	wal, err := sink.OpenWAL(cfg.WALDir, cfg.WALMaxBytes)
	if err != nil {
		return err
	}
	events := sink.New(clickhouse, sink.Options{
		Shards:        cfg.Shards,
		QueueDepth:    cfg.QueueDepth,
		FlushRows:     cfg.FlushRows,
		FlushInterval: cfg.FlushInterval,
		WAL:           wal,
	})

	locations := geo.New(cfg.GeoIPCity, cfg.GeoIPASN)
	go locations.Watch(background, time.Minute)
	if cfg.GeoIPDownload {
		downloader := geo.Downloader{Client: &http.Client{Timeout: 5 * time.Minute}, MaxAge: 32 * 24 * time.Hour}
		go downloader.Run(background, cfg.GeoIPCity, cfg.GeoIPASN)
	}

	if cfg.Secret == "" {
		slog.Warn("INGEST_SECRET (or APP_KEY) is empty: consented visitors get new ids after every restart")
	}
	identity := ingest.NewIdentity([]byte(cfg.Secret))
	go identity.RunRotation(background)

	proxies, err := ingest.ParseTrustedProxies(cfg.TrustedProxies)
	if err != nil {
		return err
	}
	var edge *ingest.Edge
	if cfg.EdgeSecret != "" {
		edge = ingest.NewEdge([]byte(cfg.EdgeSecret), cfg.EdgeWindow)
	}

	collector := ingest.New(ingest.Options{
		Sites:         sites,
		Sink:          events,
		Identity:      identity,
		Geo:           locations,
		Edge:          edge,
		RequireEdge:   cfg.EdgeRequired,
		Proxies:       proxies,
		Rate:          cfg.Rate,
		BotScoreFloor: cfg.BotScoreFloor,
		BlockedASNs:   cfg.BlockedASNs,
		Script:        tracker.Script,
		Metrics:       []ingest.MetricsWriter{events},
	})

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           collector.Handler(),
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	slog.Info(brand.Name+" ingest listening", "version", release.Version, "addr", server.Addr, "sites", sites.Len(), "shards", cfg.Shards, "edge", edge != nil)

	select {
	case err := <-failed:
		if !errors.Is(err, http.ErrServerClosed) {
			events.Close()
			return err
		}
	case <-ctx.Done():
	}

	// Handlers finish first, so nothing pushes into the sink once it closes;
	// its final flush goes to ClickHouse or, failing that, to the WAL.
	draining, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	if err := server.Shutdown(draining); err != nil {
		slog.Error(brand.Name+" ingest shutdown", "err", err)
	}
	cancel()
	events.Close()
	slog.Info(brand.Name+" ingest stopped cleanly", "accepted", collector.Stats().Accepted())

	return nil
}

func openSites(ctx context.Context, cfg config) (*ingest.Sites, error) {
	var source ingest.SiteSource
	if cfg.StaticSites != "" {
		static, err := ingest.StaticSites(cfg.StaticSites)
		if err != nil {
			return nil, err
		}
		source = static
	} else {
		db, err := openSiteDatabase(cfg.DatabaseURL)
		if err != nil {
			return nil, err
		}
		source = databaseSites(db)
	}

	sites := ingest.NewSites(source)
	loading, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := sites.Refresh(loading); err != nil {
		slog.Warn("no sites loaded yet; retrying in the background", "err", err)
	}

	return sites, nil
}
