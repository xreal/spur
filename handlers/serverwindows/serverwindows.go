// Package serverwindows receives the minutes a server's agent measured.
package serverwindows

import (
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/servers"
)

// Limits have room for an hour of windows with 40 containers each, though
// agents send ten at a time. Such a window alone has some 400 fields.
var Limits = web.Limits{Body: 1 << 20, Fields: 30_000}

// Store answers 204 once every window is safe in the outbox. The agent
// then forgets them; on 422 it drops them, on anything else it tries again.
func Store(r *web.Request) *web.Response {
	received := date.Now(r)
	server, err := model.Query[models.Server]().WhereEq("token_hash", models.HashAPIToken(r.BearerToken())).First(r)
	if db.IsNotFound(err) {
		return web.Abort(http.StatusUnauthorized)
	}
	if err != nil {
		return web.Fail(err)
	}

	var report servers.Report
	if err := r.BindInto(&report); err != nil {
		return web.Fail(err)
	}
	if err := report.Validate(); err != nil {
		return web.Fail(web.Errorf(http.StatusUnprocessableEntity, "%s", err))
	}

	if err := actions.BookServerReport(r, server, report, received); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
