// Package orbcartevents receives the signed order events an OrbCart
// environment delivers for one site.
package orbcartevents

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/actions"
	"app/pkg/events"
	"app/services"
	"app/webhooks/orbcart"
)

// OrbCart's events are a few KB; anything near this is not one of them.
const maxBody = 256 << 10

type endpoint struct {
	SiteID      uint32
	Environment string
	JWKSURL     string `db:"jwks_url"`
}

func Store(r *web.Request) *web.Response {
	site, err := db.Table("sites").
		Join("webhook_endpoints", "webhook_endpoints.site_id", "=", "sites.id").
		WhereEq("sites.public_key", r.PathValue("site")).
		WhereEq("webhook_endpoints.provider", "orbcart").
		WhereNotNull("webhook_endpoints.jwks_url").
		Select("sites.id as site_id", "sites.environment", "webhook_endpoints.jwks_url").
		First[endpoint](r)
	if err != nil {
		return web.Fail(err)
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return web.Abort(http.StatusRequestEntityTooLarge)
	}

	if refusal := verify(r, site, body); refusal != nil {
		return refusal
	}

	event, err := orbcart.Parse(body)
	if err != nil || event.ID != r.Header.Get("Webhook-Id") {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	if !event.Live(site.Environment) {
		return web.NoContent()
	}

	entry, books, err := event.Entry(site.SiteID)
	if err != nil {
		slog.WarnContext(r, "orbcart event refused", "type", event.Type, "event", event.ID, "err", err)
		return web.Abort(http.StatusUnprocessableEntity)
	}

	var entries []events.OrderLedgerEntry
	if books {
		entries = append(entries, entry)
	}
	if _, err := actions.BookOrderEvent(r, site.SiteID, event.ID, entries...); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// verify answers 503 while OrbCart's keys can't be fetched, so OrbCart
// retries the delivery instead of giving up on a refused signature.
func verify(r *web.Request, site endpoint, body []byte) *web.Response {
	keyring := services.From(r).OrbCart
	keys := func(ctx context.Context, id string) (*ecdsa.PublicKey, error) {
		return keyring.Key(ctx, site.JWKSURL, id)
	}

	err := orbcart.Verify(r, r.Request, body, keys, date.Now(r))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, orbcart.ErrKeysUnavailable):
		return web.Abort(http.StatusServiceUnavailable).WithHeader("Retry-After", "60")
	default:
		return web.Abort(http.StatusUnauthorized)
	}
}
