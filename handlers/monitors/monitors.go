// Package monitors lets a member watch up to five pages of a site.
package monitors

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/handlers/health"
	"app/models"
	"app/publicnet"
)

// Probes time out after 10 seconds, the default of every status page.
const timeoutMS = 10_000

type MonitorForm struct {
	Name            string `json:"name"`
	URL             string `json:"url"`
	Method          string `json:"method"`
	ExpectedStatus  int    `json:"expectedStatus"`
	Keyword         string `json:"keyword"`
	IntervalSeconds int    `json:"intervalSeconds"`
}

func (f *MonitorForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(64)),
		rule.Field(&f.URL, rule.Required, rule.Max(2048), rule.URL, PublicHost),
		rule.Field(&f.Method, rule.Required, rule.In(http.MethodGet, http.MethodHead)),
		rule.Field(&f.ExpectedStatus, rule.When(f.ExpectedStatus != 0, rule.Between(100, 599))),
		rule.Field(&f.Keyword, rule.Max(128), rule.When(f.Method == http.MethodHead, rule.Prohibited)),
		rule.Field(&f.IntervalSeconds, rule.Required, rule.In(60, 300)),
	)
}

func (f MonitorForm) values() db.Values {
	return db.Values{
		"name":             f.Name,
		"url":              f.URL,
		"method":           f.Method,
		"expected_status":  f.ExpectedStatus,
		"keyword":          f.Keyword,
		"interval_seconds": f.IntervalSeconds,
	}
}

// Store adds a monitor, checked within the next minute.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[MonitorForm]()
	if err != nil {
		return web.Fail(err)
	}

	site := admin.From(r).Site
	watched, err := model.Query[models.Monitor]().WhereEq("site_id", site.ID).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if watched >= health.MaxMonitors {
		return web.Invalid("url", fmt.Sprintf("A site watches at most %d pages.", health.MaxMonitors))
	}

	monitor := models.Monitor{
		SiteID:          int64(site.ID),
		Name:            form.Name,
		URL:             form.URL,
		Method:          form.Method,
		ExpectedStatus:  form.ExpectedStatus,
		Keyword:         form.Keyword,
		IntervalSeconds: form.IntervalSeconds,
		TimeoutMS:       timeoutMS,
		Enabled:         true,
		NextCheckAt:     date.Now(r),
	}
	if err := model.Create(r, &monitor); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Update changes what a monitor checks and checks it again within the
// next minute, so a fixed address closes its incident soon. Another
// address has another certificate, or none.
func Update(r *web.Request) *web.Response {
	monitor, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[MonitorForm]()
	if err != nil {
		return web.Fail(err)
	}

	values := form.values()
	values["next_check_at"] = date.Now(r)
	if form.URL != monitor.URL {
		values["tls_expires_at"] = nil
	}
	if err := model.Update(r, &monitor, values); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Destroy stops watching a page and forgets its incidents. Its probes
// stay in ClickHouse until their 90 days run out.
func Destroy(r *web.Request) *web.Response {
	monitor, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &monitor); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Find loads the monitor the route names, only among the site's own: any
// other is a 404, like a monitor that doesn't exist.
func Find(r *web.Request) (models.Monitor, error) {
	return model.Query[models.Monitor]().WhereEq("site_id", admin.From(r).Site.ID).FromRoute(r, "monitor")
}

// PublicHost turns away an address that can never be reached: a host on
// the private network or a name only this machine knows. A name that
// resolves privately later is refused at the socket on every request.
var PublicHost = rule.Func(func(_ context.Context, field validation.Field) error {
	address, err := url.Parse(field.String())
	if err != nil || publicnet.IsPublicHost(address.Hostname()) {
		return nil
	}

	return field.Fail("Only addresses on the public internet can be watched.")
})
