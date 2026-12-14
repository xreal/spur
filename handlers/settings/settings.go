// Package settings shows what a site is and whether its events arrive.
// Admins change the details; members read them. How a shop connects, the
// tracker snippet and OrbCart's orders, lives on the connection page.
package settings

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/analytics"
	"app/handlers/admin"
	"app/handlers/sites"
	"app/models"
	"app/services"
)

func Show(r *web.Request) *web.Response {
	scope := admin.From(r)
	site, err := model.Find[models.Site](r, scope.Site.ID)
	if err != nil {
		return web.Fail(err)
	}
	clickhouse := services.From(r).Analytics
	today := scope.LastDays(1)

	props := sites.Options()
	props["details"] = site
	props["tracking"] = inertia.Defer(func(ctx context.Context) (analytics.Tracking, error) {
		return clickhouse.Tracking(ctx, scope.Site.ID, today)
	}, "tracking").Rescue()

	return inertia.Render("Settings", props)
}

func Update(r *web.Request) *web.Response {
	site, err := model.Find[models.Site](r, admin.From(r).Site.ID)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[sites.Details]()
	if err != nil {
		return web.Fail(err)
	}

	form.Fill(&site)
	if err := model.Save(r, &site); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "Settings saved.")
}
