// Package deliveries is what every order webhook has in common: finding the
// site it is for, reading its body and booking what it says once.
package deliveries

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/pkg/events"
)

// maxBody leaves room for a Shopify order of hundreds of lines.
const maxBody = 2 << 20

// Delivery is one webhook as it came in, not yet verified.
type Delivery struct {
	Site     models.Site
	Endpoint models.WebhookEndpoint
	Body     []byte
}

// Receive reads a delivery for the site in the URL. A site that has not
// connected the shop system answers 404, like one that does not exist.
func Receive(r *web.Request, system models.ShopSystem) (Delivery, error) {
	site, err := model.Query[models.Site]().WhereEq("public_key", r.PathValue("site")).First(r)
	if err != nil {
		return Delivery{}, err
	}
	endpoint, err := model.Query[models.WebhookEndpoint]().
		WhereEq("site_id", site.ID).
		WhereEq("provider", system).
		First(r)
	if err != nil {
		return Delivery{}, err
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return Delivery{}, web.Errorf(http.StatusRequestEntityTooLarge, "The webhook is too large.")
	}

	return Delivery{Site: site, Endpoint: endpoint, Body: body}, nil
}

// Book records a verified event once, with the entries it adds to the
// ledger, and answers the shop.
func (d Delivery) Book(r *web.Request, eventID string, entries ...events.OrderLedgerEntry) *web.Response {
	if _, err := actions.BookOrderEvent(r, uint32(d.Site.ID), eventID, entries...); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// CustomerHash turns a shop's own customer id into the one-way hash the
// ledger keeps, for shops that can't hash it themselves. It is made with the
// oldest app key still listed, so rotating APP_KEY forgets no buyer.
func (d Delivery) CustomerHash(r *web.Request, customerID int64) (uint64, error) {
	if customerID == 0 {
		return 0, nil
	}
	encrypter, err := crypt.From(r)
	if err != nil {
		return 0, err
	}

	keys := encrypter.Keys()
	mac := hmac.New(sha256.New, keys[len(keys)-1])
	fmt.Fprintf(mac, "customer:%d:%d", d.Site.ID, customerID)

	return binary.BigEndian.Uint64(mac.Sum(nil)), nil
}
