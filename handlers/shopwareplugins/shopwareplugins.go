// Package shopwareplugins hands a site's admins the Shopware plugin, already
// set up for the site.
package shopwareplugins

import (
	"bytes"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/models"
	"app/pkg/brand"
	"app/services"
	"app/webhooks/shopware"
)

func Show(r *web.Request) *web.Response {
	site, err := model.Find[models.Site](r, admin.From(r).Site.ID)
	if err != nil {
		return web.Fail(err)
	}
	endpoint, err := model.Query[models.WebhookEndpoint]().
		WhereEq("site_id", site.ID).
		WhereEq("provider", models.Shopware).
		First(r)
	if err != nil {
		return web.Fail(err)
	}

	plugin, err := shopware.Plugin(shopware.Settings{
		WebhookURL: urls.To(r, endpoint.Provider.WebhookPath(site.PublicKey)),
		Secret:     endpoint.Secret.Value,
		ScriptURL:  services.From(r).IngestURL + brand.ScriptPath,
		SiteKey:    site.PublicKey,
	}, date.Now(r))
	if err != nil {
		return web.Fail(err)
	}

	return web.Attachment(shopware.PluginName+".zip", bytes.NewReader(plugin))
}
