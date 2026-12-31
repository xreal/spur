// Package servers renders how a site's servers and jobs are doing, and
// lets its admins add and remove servers.
package servers

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/analytics"
	"app/handlers/admin"
	"app/handlers/heartbeats"
	"app/models"
	"app/pkg/brand"
	"app/services"
)

const MaxServers = 20

// Server is a server with the word its row starts with.
type Server struct {
	models.Server
	Status models.ServerStatus `json:"status"`
}

// Job is a cron job, queue or backup with the address it calls.
type Job struct {
	models.Heartbeat
	Status models.HeartbeatStatus `json:"status"`
	DueBy  *time.Time             `json:"dueBy"`
	URL    string                 `json:"url"`
}

type usageQuery struct {
	Server int64                `json:"server"`
	Span   analytics.ServerSpan `json:"span"`
}

// Index renders Servers & jobs. How everything is doing now comes from the
// app database with the page, so it shows while ClickHouse is down; only
// the chosen server's history is a deferred read.
func Index(r *web.Request) *web.Response {
	query, err := r.Query[usageQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope := admin.From(r)

	servers, err := of(r).OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	jobs, err := heartbeats.Of(r).OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{
		"servers":    withStatus(servers, scope.Now),
		"maxServers": MaxServers,
		"jobs":       withAddress(r, jobs, scope.Now),
		"maxJobs":    heartbeats.MaxHeartbeats,
		"intervals":  heartbeats.Intervals,
		"graces":     heartbeats.Graces,
		"install":    installOn(strings.TrimSuffix(urls.To(r, "/"), "/")),
		"span":       query.span(),
	}
	if chosen := query.choose(servers); chosen != nil {
		props["chosen"] = chosen.ID
		props["usage"] = inertia.Defer(func(ctx context.Context) (analytics.ServerUsage, error) {
			return services.From(ctx).Analytics.ServerUsage(ctx, scope.Site.ID, uint32(chosen.ID), query.span(), scope.Now)
		}, "usage").Rescue()
	}

	return inertia.Render("Servers", props)
}

type ServerForm struct {
	Name string `json:"name"`
}

func (f *ServerForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(64)))
}

// Store adds a server and shows its agent's token this once.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[ServerForm]()
	if err != nil {
		return web.Fail(err)
	}
	names, err := of(r).Pluck[string](r, "name")
	if err != nil {
		return web.Fail(err)
	}
	if len(names) >= MaxServers {
		return web.Invalid("name", fmt.Sprintf("A site has at most %d servers.", MaxServers))
	}
	if slices.Contains(names, form.Name) {
		return web.Invalid("name", "There is a server with this name already.")
	}

	server, token, err := actions.AddServer(r, int64(admin.From(r).Site.ID), form.Name)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "token", map[string]any{"server": server.Name, "value": token})

	return web.Back()
}

// Destroy forgets a server, so its agent's token stops working. Its history
// stays in ClickHouse until it runs out.
func Destroy(r *web.Request) *web.Response {
	server, err := of(r).FromRoute(r, "server")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &server); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// of are the servers of the site the request is about, and only those.
func of(r *web.Request) *model.Builder[models.Server] {
	return model.Query[models.Server]().WhereEq("site_id", admin.From(r).Site.ID)
}

func (q usageQuery) span() analytics.ServerSpan {
	if slices.Contains(analytics.ServerSpans, q.Span) {
		return q.Span
	}

	return analytics.ServerDay
}

// choose is the server asked for, else the first that has figures to show.
func (q usageQuery) choose(servers []models.Server) *models.Server {
	var asked, first *models.Server
	for i := range servers {
		if servers[i].LastSeenAt == nil {
			continue
		}
		first = cmp.Or(first, &servers[i])
		if servers[i].ID == q.Server {
			asked = &servers[i]
		}
	}

	return cmp.Or(asked, first)
}

func withStatus(servers []models.Server, now time.Time) []Server {
	listed := make([]Server, len(servers))
	for i, server := range servers {
		listed[i] = Server{Server: server, Status: server.Status(now)}
	}

	return listed
}

func withAddress(r *web.Request, jobs []models.Heartbeat, now time.Time) []Job {
	listed := make([]Job, len(jobs))
	for i, job := range jobs {
		listed[i] = Job{Heartbeat: job, Status: job.Status(now), URL: urls.To(r, "/ping/"+job.Token)}
		if job.LastPingAt != nil {
			listed[i].DueBy = new(job.DueBy())
		}
	}

	return listed
}

// installOn are the lines to paste on a server. The installer asks for the
// token, so it stays out of the shell's history.
func installOn(address string) string {
	return fmt.Sprintf("curl -fsSL %s/releases/latest/download/spur-agent-$(uname -m).tar.gz | tar -xz\nsudo ./spur-agent/install.sh %s",
		brand.Repository, address)
}
