// Package layouts keeps a member's own arrangement of the overview.
package layouts

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/admin"
	"app/models"
)

// LayoutForm is an arrangement of the overview's widgets, in order.
type LayoutForm struct {
	Widgets []WidgetForm `json:"widgets"`
}

func (f *LayoutForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Widgets, rule.Required, rule.Max(len(models.OverviewLayout.Widgets))),
	)
}

type WidgetForm struct {
	ID     string      `json:"id"`
	Size   models.Size `json:"size"`
	Hidden bool        `json:"hidden"`
}

func (w *WidgetForm) Rules() validation.Rules {
	return validation.For(w,
		rule.Field(&w.ID, rule.Required, rule.In(models.OverviewLayout.IDs()...)),
		rule.Field(&w.Size, rule.Required, rule.In(models.Small, models.Medium, models.Large)),
	)
}

// Layout is the arrangement as a board stores it, fitted to the overview.
func (f LayoutForm) Layout() models.Layout {
	layout := models.Layout{Version: models.LayoutVersion}
	for _, widget := range f.Widgets {
		layout.Widgets = append(layout.Widgets, models.Widget{ID: widget.ID, Size: widget.Size, Hidden: widget.Hidden})
	}

	return layout.Fit(models.OverviewLayout)
}

// Update keeps the member's own arrangement of the overview.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[LayoutForm]()
	if err != nil {
		return web.Fail(err)
	}

	site := admin.From(r).Site
	if err := actions.SaveMemberLayout(r, site.ID, models.CurrentUser(r).ID, models.OverviewBoard, form.Layout()); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Destroy drops the member's own arrangement, back to the team's or Spur's.
func Destroy(r *web.Request) *web.Response {
	site := admin.From(r).Site
	if err := actions.ForgetMemberLayout(r, site.ID, models.CurrentUser(r).ID, models.OverviewBoard); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
