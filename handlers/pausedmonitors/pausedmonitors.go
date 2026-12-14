// Package pausedmonitors pauses a monitor during planned maintenance and
// resumes it after. Pausing ends an open incident there, so maintenance
// never counts as an outage, and the resumed monitor starts over.
package pausedmonitors

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/monitors"
	"app/models"
)

// Store pauses the monitor.
func Store(r *web.Request) *web.Response {
	monitor, err := monitors.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		paused := db.Values{"enabled": false, "status": models.MonitorPending, "consecutive_failures": 0}
		if err := model.Update(ctx, &monitor, paused); err != nil {
			return err
		}
		_, err := model.Query[models.MonitorIncident]().
			WhereEq("monitor_id", monitor.ID).
			WhereNull("resolved_at").
			Update(ctx, db.Values{"resolved_at": date.Now(ctx)})

		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Destroy resumes the monitor and checks it within the next minute.
func Destroy(r *web.Request) *web.Response {
	monitor, err := monitors.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &monitor, db.Values{"enabled": true, "next_check_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
