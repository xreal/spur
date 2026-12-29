// Package orbcartevents receives the signed order events an OrbCart
// environment delivers for one site.
package orbcartevents

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"log/slog"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/handlers/deliveries"
	"app/models"
	"app/services"
	"app/webhooks/orbcart"
)

func Store(r *web.Request) *web.Response {
	delivery, err := deliveries.Receive(r, models.OrbCart)
	if err != nil {
		return web.Fail(err)
	}
	if refusal := verify(r, delivery); refusal != nil {
		return refusal
	}

	event, err := orbcart.Parse(delivery.Body)
	if err != nil || event.ID != r.Header.Get("Webhook-Id") {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	if !event.Live(delivery.Site.Environment) {
		return web.NoContent()
	}

	entry, books, err := event.Entry(uint32(delivery.Site.ID))
	if err != nil {
		slog.WarnContext(r, "orbcart event refused", "type", event.Type, "event", event.ID, "err", err)
		return web.Abort(http.StatusUnprocessableEntity)
	}
	if !books {
		return delivery.Book(r, event.ID)
	}

	return delivery.Book(r, event.ID, entry)
}

// verify answers 503 while OrbCart's keys can't be fetched, so OrbCart
// retries the delivery instead of giving up on a refused signature.
func verify(r *web.Request, delivery deliveries.Delivery) *web.Response {
	if delivery.Endpoint.JWKSURL == nil {
		return web.Abort(http.StatusNotFound)
	}
	keyring := services.From(r).OrbCart
	keys := func(ctx context.Context, id string) (*ecdsa.PublicKey, error) {
		return keyring.Key(ctx, *delivery.Endpoint.JWKSURL, id)
	}

	err := orbcart.Verify(r, r.Request, delivery.Body, keys, date.Now(r))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, orbcart.ErrKeysUnavailable):
		return web.Abort(http.StatusServiceUnavailable).WithHeader("Retry-After", "60")
	default:
		return web.Abort(http.StatusUnauthorized)
	}
}
