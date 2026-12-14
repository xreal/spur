// Package connection walks a site's team through connecting the shop: the
// tracker on its pages, a live check that its events arrive and, if the
// shop runs on OrbCart, its signed orders. A new site opens here, and the
// page stays reachable for a new storefront or a reinstall.
package connection

import (
	"context"
	"fmt"
	"html"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/admin"
	"app/models"
	"app/pkg/brand"
	"app/services"
)

// OrbCart is the order webhook as OrbCart's settings ask for it: the URL
// it posts to, and the JWKS its signatures are verified against.
type OrbCart struct {
	URL  string  `json:"url"`
	JWKS *string `json:"jwks"`
}

// Show renders the checklist. Whether events arrive loads deferred, so the
// page stands while ClickHouse is away, and the page polls the latest
// arrival alone until one comes in.
func Show(r *web.Request) *web.Response {
	scope := admin.From(r)
	site, err := model.Find[models.Site](r, scope.Site.ID)
	if err != nil {
		return web.Fail(err)
	}
	jwks, err := orbcartJWKS(r, site.ID)
	if err != nil {
		return web.Fail(err)
	}
	ingest := services.From(r).IngestURL
	webhook := urls.To(r, "/webhooks/orbcart/"+site.PublicKey)
	clickhouse := services.From(r).Analytics
	today := scope.LastDays(1)

	return inertia.Render("Connect", inertia.Props{
		"domain":        site.Domain,
		"snippet":       Snippet(ingest, site.PublicKey),
		"storefrontEnv": variable("URL", ingest) + "\n" + variable("SITE", site.PublicKey),
		"orbcartEnv":    variable("WEBHOOK_URL", webhook),
		"orbcart":       OrbCart{URL: webhook, JWKS: jwks},
		"tracking": inertia.Defer(func(ctx context.Context) (analytics.Tracking, error) {
			return clickhouse.Tracking(ctx, scope.Site.ID, today)
		}, "tracking").Rescue(),
		"arrival": inertia.Defer(func(ctx context.Context) (*analytics.Arrival, error) {
			return clickhouse.LastArrival(ctx, scope.Site.ID, scope.Now)
		}, "arrival").Rescue(),
	})
}

// Snippet is the script tag a shop puts on every page. Deferred, it never
// holds up the page it counts.
func Snippet(ingestURL, publicKey string) string {
	return fmt.Sprintf(`<script defer src="%s" data-site="%s"></script>`,
		html.EscapeString(ingestURL+brand.ScriptPath), html.EscapeString(publicKey))
}

// variable is a line of an .env file, as OrbCommerce's storefront and
// OrbCart read their settings for the product.
func variable(name, value string) string {
	return brand.EnvPrefix + name + "=" + value
}

func orbcartJWKS(ctx context.Context, siteID int64) (*string, error) {
	found, err := db.Table("webhook_endpoints").
		WhereEq("site_id", siteID).
		WhereEq("provider", "orbcart").
		Pluck[*string](ctx, "jwks_url")
	if err != nil || len(found) == 0 {
		return nil, err
	}

	return found[0], nil
}
