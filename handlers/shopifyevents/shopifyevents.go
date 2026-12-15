// Package shopifyevents receives the order, cancellation and refund webhooks
// of a Shopify store.
package shopifyevents

import (
	"log/slog"
	"net/http"

	"go.laravel.com/web"

	"app/handlers/deliveries"
	"app/models"
	"app/webhooks/shopify"
)

// Store books one webhook. A signed one that can't be read is reported and
// still accepted: sending it again would not help, and Shopify removes a
// subscription whose deliveries keep failing.
func Store(r *web.Request) *web.Response {
	delivery, err := deliveries.Receive(r, models.Shopify)
	if err != nil {
		return web.Fail(err)
	}
	if err := shopify.Verify(delivery.Endpoint.Secret.Value, r.Header, delivery.Body); err != nil {
		return web.Abort(http.StatusUnauthorized)
	}

	event, err := shopify.Parse(r.Header, delivery.Body)
	if err != nil {
		slog.ErrorContext(r, "shopify webhook not booked", "site", delivery.Site.ID, "topic", r.Header.Get("X-Shopify-Topic"), "webhook", r.Header.Get("X-Shopify-Webhook-Id"), "err", err)
		return web.NoContent()
	}
	if event.ID == "" || event.Test == delivery.Site.Live() {
		return web.NoContent()
	}
	if event.Entry == nil {
		return delivery.Book(r, event.ID)
	}

	event.Entry.SiteID = uint32(delivery.Site.ID)
	if event.Entry.CustomerHash, err = delivery.CustomerHash(r, event.Customer); err != nil {
		return web.Fail(err)
	}

	return delivery.Book(r, event.ID, *event.Entry)
}
