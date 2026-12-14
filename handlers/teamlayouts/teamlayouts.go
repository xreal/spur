// Package teamlayouts makes an arrangement of the overview the team's.
// Only admins may.
package teamlayouts

import (
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/admin"
	"app/handlers/layouts"
	"app/models"
)

// Update shares the arrangement with every member who has none of their own.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[layouts.LayoutForm]()
	if err != nil {
		return web.Fail(err)
	}

	site := admin.From(r).Site
	if err := actions.ShareLayout(r, site.ID, models.CurrentUser(r).ID, models.OverviewBoard, form.Layout()); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
