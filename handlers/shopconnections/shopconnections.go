// Package shopconnections connects a site to the shop systems that share a
// signing secret with it: Shopify makes its own, every other one gets ours.
package shopconnections

import (
	"errors"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/models"
	"app/webhooks/signature"
)

// Systems are the ones connected by a secret, as they appear in the URL.
var Systems = []string{string(models.Shopify), string(models.Shopware), string(models.OtherShop)}

type shopifyForm struct {
	Secret string `json:"secret"`
}

func (f *shopifyForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Secret, rule.Required, rule.Min(16), rule.Max(255)))
}

// Update connects a shop system. Saving Shopify again replaces its secret;
// any other keeps the one the shop may already sign with.
func Update(r *web.Request) *web.Response {
	system := models.ShopSystem(r.PathValue("system"))
	secret := signature.NewSecret()
	if system == models.Shopify {
		form, err := r.Validate[shopifyForm]()
		if err != nil {
			return web.Fail(err)
		}
		secret = form.Secret
	}

	endpoint, err := find(r, system)
	_, missing := errors.AsType[*db.NotFoundError](err)
	switch {
	case missing:
		encrypted := crypt.NewEncrypted(secret)
		endpoint = models.WebhookEndpoint{SiteID: int64(admin.From(r).Site.ID), Provider: system, Secret: &encrypted}
		err = model.Create(r, &endpoint)
	case err == nil && system == models.Shopify:
		encrypted := crypt.NewEncrypted(secret)
		endpoint.Secret = &encrypted
		err = model.Save(r, &endpoint)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "Shop connected.")
}

// Destroy disconnects a shop system; its webhooks are refused from then on.
func Destroy(r *web.Request) *web.Response {
	endpoint, err := find(r, models.ShopSystem(r.PathValue("system")))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &endpoint); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "Shop disconnected.")
}

func find(r *web.Request, system models.ShopSystem) (models.WebhookEndpoint, error) {
	return model.Query[models.WebhookEndpoint]().
		WhereEq("site_id", admin.From(r).Site.ID).
		WhereEq("provider", system).
		First(r)
}
