// Package eventunits keeps what the value of each of a site's own events
// measures, the same on every board.
package eventunits

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/analytics/catalog"
	"app/handlers/admin"
	"app/models"
)

// UnitForm names an event and the unit of its value.
type UnitForm struct {
	Event string       `json:"event"`
	Unit  catalog.Unit `json:"unit"`
}

func (f *UnitForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Event, rule.Required, rule.Regex(`^[a-z][a-z0-9_]{0,63}$`)),
		rule.Field(&f.Unit, rule.Required, rule.In(catalog.Measures()...)),
	)
}

// Update sets the unit of an event's value for the whole site.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[UnitForm]()
	if err != nil {
		return web.Fail(err)
	}

	site := admin.From(r).Site
	_, _, err = model.UpdateOrCreate[models.EventUnit](r,
		db.Values{"site_id": site.ID, "event": form.Event},
		db.Values{"unit": form.Unit},
	)
	if err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
