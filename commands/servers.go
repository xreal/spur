package commands

import (
	"context"
	"flag"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

// AddServer registers a server for its agent to report about. The token is
// the only thing on standard output, so a script can take it from there.
type AddServer struct{ site string }

func (*AddServer) Name() string { return "server:add" }

func (*AddServer) Description() string { return "Register a server and print the token for its agent" }

func (*AddServer) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "NAME", Description: "What to call the server, such as web-1", Required: true}}
}

func (c *AddServer) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.site, "site", "", "The `domain` of the shop it runs; needed once there are several")
}

func (c *AddServer) Run(ctx context.Context, out *console.Console) error {
	name := out.Args[0]
	if len(name) > 64 {
		out.Error("A server's name has at most 64 characters.")

		return console.Exit(1)
	}
	site, err := theSite(ctx, out, c.site)
	if err != nil {
		return err
	}
	taken, err := model.Query[models.Server]().WhereEq("site_id", site.ID).WhereEq("name", name).Exists(ctx)
	if err != nil {
		return err
	}
	if taken {
		out.Errorf("%s already has a server named %s. Remove it first to give it a new token.", site.Domain, name)

		return console.Exit(1)
	}

	_, token, err := actions.AddServer(ctx, site.ID, name)
	if err != nil {
		return err
	}
	out.Successf("Added %s to %s. This is its agent's token, shown only this once:", name, site.Domain)
	out.Line(token)

	return nil
}

// theSite is the one named by its domain, or the only one there is.
func theSite(ctx context.Context, out *console.Console, domain string) (models.Site, error) {
	query := model.Query[models.Site]()
	if domain != "" {
		query = query.WhereEq("domain", domain)
	}
	sites, err := query.OrderBy("id").Limit(2).Get(ctx)
	switch {
	case err != nil:
		return models.Site{}, err
	case len(sites) == 1:
		return sites[0], nil
	case domain != "":
		out.Errorf("No site has the domain %s.", domain)
	case len(sites) == 0:
		out.Error("There is no site yet. Add your shop in the dashboard first.")
	default:
		out.Error("Name the shop the server runs with --site=DOMAIN.")
	}

	return models.Site{}, console.Exit(1)
}

// ListServers shows whose agents still report.
type ListServers struct{}

func (*ListServers) Name() string { return "server:list" }

func (*ListServers) Description() string {
	return "List the servers and when their agents last reported"
}

func (*ListServers) Run(ctx context.Context, out *console.Console) error {
	servers, err := db.Table("servers").
		Join("sites", "sites.id", "=", "servers.site_id").
		OrderBy("servers.id").
		Select("servers.id", "servers.name", "sites.domain", "servers.agent_version", "servers.last_seen_at").
		Get[listedServer](ctx)
	if err != nil {
		return err
	}
	if len(servers) == 0 {
		out.Line("No servers yet. Register one with server:add NAME.")

		return nil
	}

	rows := make([][]string, len(servers))
	for i, server := range servers {
		rows[i] = []string{server.Name, server.Domain, server.AgentVersion, server.lastSeen(out, date.Now(ctx))}
	}
	out.Table([]string{"Server", "Site", "Agent", "Last report"}, rows)

	return nil
}

type listedServer struct {
	ID           int64
	Name         string
	Domain       string
	AgentVersion string
	LastSeenAt   *time.Time
}

func (s listedServer) lastSeen(out *console.Console, now time.Time) string {
	if s.LastSeenAt == nil {
		return out.Paint(console.Warning, "never")
	}
	ago := now.Sub(*s.LastSeenAt).Truncate(time.Second)
	if ago >= models.SilentAfter {
		return out.Paint(console.Error, ago.String()+" ago")
	}

	return out.Paint(console.Success, ago.String()+" ago")
}

// RemoveServer revokes an agent's token by forgetting its server. The
// figures already collected stay in ClickHouse.
type RemoveServer struct{ site string }

func (*RemoveServer) Name() string { return "server:remove" }

func (*RemoveServer) Description() string {
	return "Remove a server, so its agent's token stops working"
}

func (*RemoveServer) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "NAME", Description: "The server's name, as server:list shows it", Required: true}}
}

func (c *RemoveServer) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.site, "site", "", "The `domain` of the shop it runs; needed once there are several")
}

func (c *RemoveServer) Run(ctx context.Context, out *console.Console) error {
	name := out.Args[0]
	site, err := theSite(ctx, out, c.site)
	if err != nil {
		return err
	}
	server, err := model.Query[models.Server]().WhereEq("site_id", site.ID).WhereEq("name", name).First(ctx)
	if db.IsNotFound(err) {
		out.Errorf("%s has no server named %s.", site.Domain, name)

		return console.Exit(1)
	}
	if err != nil {
		return err
	}

	if err := model.Delete(ctx, &server); err != nil {
		return err
	}
	out.Successf("Removed %s. Its agent's token no longer works.", name)

	return nil
}
