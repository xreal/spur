package services

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"

	"app/analytics"
	"app/analytics/catalog"
	"app/datasets"
	"app/favicon"
	"app/pkg/brand"
	"app/pkg/events"
	"app/publicnet"
	"app/servers"
	"app/uptime"
	"app/webhooks/orbcart"
)

type Analytics interface {
	Pulse(ctx context.Context, siteID uint32, currency string, period analytics.Period) (analytics.Pulse, error)
	Overview(ctx context.Context, siteID uint32, currency string, period analytics.Period, against []analytics.Comparison) (analytics.Overview, error)
	TopProducts(ctx context.Context, siteID uint32, period analytics.Period, against []analytics.Period, limit int) ([]analytics.TopProduct, error)
	Channels(ctx context.Context, siteID uint32, currency string, period analytics.Period, against []analytics.Period) (analytics.Channels, error)
	Products(ctx context.Context, siteID uint32, period analytics.Period, filter analytics.ProductFilter) (analytics.ProductPage, error)
	ProductDetail(ctx context.Context, siteID uint32, period analytics.Period, sku string) (analytics.ProductDetail, error)
	Stock(ctx context.Context, siteID uint32, period analytics.Period) (analytics.Stock, error)
	ZeroResultSearches(ctx context.Context, siteID uint32, period analytics.Period, limit int) ([]analytics.ZeroResultSearch, error)
	Searches(ctx context.Context, siteID uint32, period analytics.Period, zeroOnly bool, limit int) (analytics.Searches, error)
	Sources(ctx context.Context, siteID uint32, currency string, period analytics.Period, by analytics.Breakdown, filter analytics.SourceFilter, limit int) (analytics.Sources, error)
	ChannelRevenue(ctx context.Context, siteID uint32, currency string, period analytics.Period, filter analytics.SourceFilter) (analytics.ChannelRevenue, error)
	Segments(ctx context.Context, siteID uint32, currency string, period analytics.Period, by analytics.Dimension, filter analytics.AudienceFilter, limit int) (analytics.Segments, error)
	Activity(ctx context.Context, siteID uint32, now time.Time) (analytics.Activity, error)
	Live(ctx context.Context, siteID uint32, currency string, now time.Time, limit int) (analytics.Live, error)
	LastArrival(ctx context.Context, siteID uint32, now time.Time) (*analytics.Arrival, error)
	Checkout(ctx context.Context, siteID uint32, period analytics.Period, filter analytics.CheckoutFilter) (analytics.Checkout, error)
	Friction(ctx context.Context, siteID uint32, period analytics.Period, limit int) (analytics.Friction, error)
	Choices(ctx context.Context, siteID uint32, currency string, period analytics.Period, by analytics.Choice, filter analytics.CheckoutFilter, limit int) (analytics.Choices, error)
	OrderHours(ctx context.Context, siteID uint32, currency string, period analytics.Period) (analytics.OrderHours, error)
	Surfaces(ctx context.Context, siteID uint32, currency string, period analytics.Period) (analytics.Surfaces, error)
	Pages(ctx context.Context, siteID uint32, period analytics.Period, filter analytics.PageFilter, limit int) (analytics.Pages, error)
	Exits(ctx context.Context, siteID uint32, period analytics.Period, filter analytics.PageFilter, limit int) (analytics.Exits, error)
	Goals(ctx context.Context, siteID uint32, period analytics.Period, filter analytics.GoalFilter, limit int) (analytics.Goals, error)
	Customers(ctx context.Context, siteID uint32, currency string, period analytics.Period) (analytics.Customers, error)
	Cohorts(ctx context.Context, siteID uint32, period analytics.Period) (analytics.Cohorts, error)
	OrderValues(ctx context.Context, siteID uint32, currency string, period analytics.Period) (analytics.OrderValues, error)
	Journeys(ctx context.Context, siteID uint32, period analytics.Period) (analytics.Journeys, error)
	VitalsSummary(ctx context.Context, siteID uint32, period analytics.Period, filter analytics.VitalsFilter) (analytics.VitalsSummary, error)
	SlowestPages(ctx context.Context, siteID uint32, period analytics.Period, filter analytics.VitalsFilter, minSamples uint64, limit int) ([]analytics.PageVitals, error)
	SpeedConversion(ctx context.Context, siteID uint32, period analytics.Period, filter analytics.VitalsFilter) (analytics.SpeedConversion, error)
	UptimeHistory(ctx context.Context, siteID uint32, days analytics.Period) ([]analytics.MonitorUptime, error)
	UptimeLatency(ctx context.Context, siteID uint32, period analytics.Period) (analytics.UptimeLatency, error)
	Tracking(ctx context.Context, siteID uint32, period analytics.Period) (analytics.Tracking, error)
	OrderGap(ctx context.Context, siteID uint32, now time.Time, hours int) (analytics.OrderGap, error)
	ConversionShift(ctx context.Context, siteID uint32, now time.Time) (analytics.ConversionShift, error)
	Metric(ctx context.Context, siteID uint32, currency string, period analytics.Period, query catalog.Query) (analytics.Series, error)
	CustomEvents(ctx context.Context, siteID uint32, period analytics.Period) ([]analytics.CustomEvent, error)
	CostCoverage(ctx context.Context, siteID uint32, period analytics.Period, limit int) (analytics.CostCoverage, error)
	RecordLedger(ctx context.Context, token string, entries []events.OrderLedgerEntry) error
	RecordDatasetDeltas(ctx context.Context, token string, deltas []datasets.Delta) error
	RecordUptimeChecks(ctx context.Context, token string, checks []analytics.UptimeCheck) error
	RecordServerReadings(ctx context.Context, token string, readings []servers.Reading) error
	ServerUsage(ctx context.Context, siteID, serverID uint32, span analytics.ServerSpan, now time.Time) (analytics.ServerUsage, error)
	Outbound(ctx context.Context, siteID uint32, now time.Time) ([]analytics.Outbound, error)
	Close() error
}

type Services struct {
	Analytics Analytics
	Favicons  *favicon.Store
	OrbCart   *orbcart.Keyring
	Uptime    *uptime.Prober
	Webhooks  *httpclient.Client

	// StartedAt is when this process began. What stayed silent before then
	// may have been talking to a Spur that was down.
	StartedAt time.Time

	// IngestURL is where shops' browsers reach the ingest, the origin of
	// the tracker snippet.
	IngestURL string

	// SetupCode guards the first-run page of an install the installer set
	// up: only who reads the server's environment may claim it. Empty
	// leaves the page open, as on a developer's machine.
	SetupCode string

	// Landing shows the marketing page and the demo, on the one host that
	// presents the product. Everywhere else / opens the dashboard.
	Landing bool

	// PrivateJWKS lets OrbCart keys come from a private address, for an
	// OrbCart test environment on this machine. Site admins type the JWKS
	// URL in, so anywhere else it must stay on the public internet.
	PrivateJWKS bool
}

// A failed uptime probe is repeated after this long, enough for a
// restarting server or a dropped route to come back.
const confirmAfter = 12 * time.Second

func New(env *config.Env, app *laravel.App) Services {
	clickhouse, err := analytics.Open(env.String("CLICKHOUSE_URL", analytics.LocalURL))
	if err != nil {
		// A malformed URL is a deploy mistake; Laravel's own invalid settings stop startup too.
		panic(fmt.Errorf("services: CLICKHOUSE_URL: %w", err))
	}

	environment := env.String("APP_ENV", "production")
	privateJWKS := env.Bool("ORBCART_PRIVATE_JWKS", environment == "local" || environment == "testing")

	return Services{
		Analytics:   clickhouse,
		Favicons:    favicon.New(env.Bool("FAVICONS_FETCH", true)),
		OrbCart:     orbcart.NewKeyring(jwksClient(privateJWKS)),
		Uptime:      uptime.NewProber(uptime.Options{ConfirmAfter: confirmAfter}),
		Webhooks:    webhooks(),
		StartedAt:   time.Now(),
		IngestURL:   ingestURL(env),
		SetupCode:   env.String("SETUP_CODE"),
		Landing:     env.Bool("APP_LANDING"),
		PrivateJWKS: privateJWKS,
	}
}

// Without INGEST_PUBLIC_URL the snippet points at the ingest's own listen
// address, which only works on the machine that runs it.
func ingestURL(env *config.Env) string {
	fallback := "http://" + env.String("INGEST_ADDR", "127.0.0.1:8088")

	return strings.TrimSuffix(env.String("INGEST_PUBLIC_URL", fallback), "/")
}

// jwksClient fetches OrbCart's signing keys from the URL a site admin
// typed in, so it dials only public addresses unless private ones are
// explicitly allowed.
func jwksClient(private bool) *http.Client {
	var allowed []netip.Prefix
	if private {
		allowed = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0")}
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: publicnet.Control(allowed)}

	return &http.Client{
		Transport:     &http.Transport{Proxy: nil, DialContext: dialer.DialContext, TLSHandshakeTimeout: 5 * time.Second},
		CheckRedirect: refuseRedirects,
	}
}

// webhooks posts alerts to addresses merchants typed in, so it reaches only
// the public internet and follows no redirect to anywhere else.
func webhooks() *httpclient.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: publicnet.Control(nil)}
	transport := &http.Transport{
		Proxy:               nil,
		DialContext:         dialer.DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
		MaxIdleConnsPerHost: 2,
		IdleConnTimeout:     90 * time.Second,
	}

	return httpclient.Transport(transport).
		CheckRedirect(refuseRedirects).
		Timeout(10 * time.Second).
		UserAgent(brand.WebhookAgent).
		EnsureSuccessful()
}

// A JWKS is only trusted at the URL its endpoint names, and an alert goes
// only where the merchant pointed it.
func refuseRedirects(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// Close releases the pools Laravel does not own; App.Close only closes its
// own database, queue and Redis connections.
func (s *Services) Close() error {
	return s.Analytics.Close()
}
