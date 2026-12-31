// Package heartbeats lets a member have Spur expect the calls of a site's
// cron jobs, queues and backups.
package heartbeats

import (
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/models"
)

const MaxHeartbeats = 50

// Intervals are how far apart a job's calls may be, and Graces how much
// longer it may take before anyone is told; both in minutes.
var (
	Intervals = []int{1, 5, 15, 30, 60, 6 * 60, 12 * 60, 24 * 60, 7 * 24 * 60, 31 * 24 * 60}
	Graces    = []int{5, 15, 60, 3 * 60, 12 * 60}
)

type HeartbeatForm struct {
	Name         string `json:"name"`
	EveryMinutes int    `json:"everyMinutes"`
	GraceMinutes int    `json:"graceMinutes"`
	MinValue     *int64 `json:"minValue"`
	MaxValue     *int64 `json:"maxValue"`
}

func (f *HeartbeatForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(64)),
		rule.Field(&f.EveryMinutes, rule.Required, rule.In(Intervals...)),
		rule.Field(&f.GraceMinutes, rule.Required, rule.In(Graces...)),
	)
}

func (f HeartbeatForm) values() db.Values {
	return db.Values{
		"name":          f.Name,
		"every_minutes": f.EveryMinutes,
		"grace_minutes": f.GraceMinutes,
		"min_value":     f.MinValue,
		"max_value":     f.MaxValue,
	}
}

// Store adds a job. It counts as late only once it has called before.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[HeartbeatForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.contradicts() {
		return contradiction()
	}

	count, err := Of(r).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if count >= MaxHeartbeats {
		return web.Invalid("name", fmt.Sprintf("A site has at most %d jobs.", MaxHeartbeats))
	}

	heartbeat := models.Heartbeat{
		SiteID:       int64(admin.From(r).Site.ID),
		Name:         form.Name,
		Token:        models.NewHeartbeatToken(),
		EveryMinutes: form.EveryMinutes,
		GraceMinutes: form.GraceMinutes,
		MinValue:     form.MinValue,
		MaxValue:     form.MaxValue,
	}
	if err := model.Create(r, &heartbeat); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Update changes what is expected of a job; its address stays.
func Update(r *web.Request) *web.Response {
	heartbeat, err := Of(r).FromRoute(r, "heartbeat")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[HeartbeatForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.contradicts() {
		return contradiction()
	}
	if err := model.Update(r, &heartbeat, form.values()); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Destroy stops expecting a job; its address answers 404 from then on.
func Destroy(r *web.Request) *web.Response {
	heartbeat, err := Of(r).FromRoute(r, "heartbeat")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &heartbeat); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Of are the jobs of the site the request is about, and only those.
func Of(r *web.Request) *model.Builder[models.Heartbeat] {
	return model.Query[models.Heartbeat]().WhereEq("site_id", admin.From(r).Site.ID)
}

func (f HeartbeatForm) contradicts() bool {
	return f.MinValue != nil && f.MaxValue != nil && *f.MinValue > *f.MaxValue
}

func contradiction() *web.Response {
	return web.Invalid("maxValue", "The upper limit is below the lower one.")
}
