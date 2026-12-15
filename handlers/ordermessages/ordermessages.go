// Package ordermessages receives the plain order messages of the Shopware
// plugin and of shops that send them from their own code.
package ordermessages

import (
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/handlers/deliveries"
	"app/models"
	"app/webhooks/orders"
	"app/webhooks/signature"
)

// A signed id names the message for good; it only has to fit its column.
const maxID = 128

// StoreFrom books the messages one shop system sends. A refused one says
// why, because a developer reads the answer.
func StoreFrom(system models.ShopSystem) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		delivery, err := deliveries.Receive(r, system)
		if err != nil {
			return web.Fail(err)
		}
		if err := signature.Verify(delivery.Endpoint.Secret.Value, r.Header, delivery.Body, date.Now(r)); err != nil {
			return refuse(http.StatusUnauthorized, "The signature does not match. Check the signing secret and the server's clock.")
		}

		id := r.Header.Get(signature.IDHeader)
		if len(id) > maxID {
			return refuse(http.StatusUnprocessableEntity, "webhook-id is longer than 128 characters")
		}
		message, err := orders.Parse(delivery.Body)
		if err != nil {
			return refuse(http.StatusUnprocessableEntity, err.Error())
		}

		eventID := string(system) + ":" + id
		entry := message.Entry(uint32(delivery.Site.ID), eventID)
		if err := entry.Validate(); err != nil {
			return refuse(http.StatusUnprocessableEntity, err.Error())
		}

		return delivery.Book(r, eventID, entry)
	}
}

func refuse(status int, reason string) *web.Response {
	return web.JSON(map[string]string{"error": reason}).WithStatus(status)
}
