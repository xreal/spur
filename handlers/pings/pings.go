// Package pings hears from a site's jobs. The address itself is the
// permission, so a crontab needs nothing but curl.
package pings

import (
	"net/http"
	"strconv"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Start is called by a job that wants its running time known.
func Start(r *web.Request) *web.Response {
	heartbeat, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.StartHeartbeat(r, heartbeat); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// Store is called by a job that is done.
func Store(r *web.Request) *web.Response {
	return finish(r, false)
}

// Fail is called by a job that knows it went wrong, to be heard at once.
func Fail(r *web.Request) *web.Response {
	return finish(r, true)
}

func finish(r *web.Request, failed bool) *web.Response {
	heartbeat, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	value, err := valueOf(r)
	if err != nil {
		return web.Fail(web.Errorf(http.StatusUnprocessableEntity, "The value is a whole number, such as 12."))
	}
	if err := actions.FinishHeartbeat(r, heartbeat, failed, value); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func find(r *web.Request) (models.Heartbeat, error) {
	return model.Query[models.Heartbeat]().WhereEq("token", r.PathValue("token")).First(r)
}

func valueOf(r *web.Request) (*int64, error) {
	sent := r.URL.Query().Get("value")
	if sent == "" {
		return nil, nil
	}
	value, err := strconv.ParseInt(sent, 10, 64)

	return &value, err
}
