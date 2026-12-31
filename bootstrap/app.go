package bootstrap

import (
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/notification"
	"go.laravel.com/web"

	"app/actions"
	"app/analytics"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/mails"
	"app/models"
	"app/notifications/webhook"
	"app/pkg/brand"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Bare:     routes.Bare,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// Share links may be framed on other sites, so the security
			// headers run per group, where a route can leave them out...
			m.Remove(middleware.SecurityHeaders{})
			m.Web.Prepend(middleware.SecurityHeaders{})
			m.API.Prepend(middleware.SecurityHeaders{})

			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				PreserveBigIntegers: true,
				Share:               share,
				ErrorPage:           "Error",
				EncryptHistory:      true,
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		NotificationChannels: []notification.Channel{webhook.Channel},

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Configure: configure,
		Services:  laravel.BuildServices(services.New),
		Register:  register,
		Ticks: []laravel.Tick{{
			Name:          "flush-order-ledger",
			Every:         2 * time.Second,
			Jitter:        500 * time.Millisecond,
			When:          func(host laravel.Host) bool { return host.IsServer() },
			Run:           actions.FlushLedger,
			RunOnShutdown: true,
		}, {
			Name:          "flush-datasets",
			Every:         2 * time.Second,
			Jitter:        500 * time.Millisecond,
			When:          func(host laravel.Host) bool { return host.IsServer() },
			Run:           actions.FlushDatasets,
			RunOnShutdown: true,
		}, {
			// Agents report once a minute, so flushing more often would only
			// make smaller parts in ClickHouse.
			Name:          "flush-server-readings",
			Every:         time.Minute,
			Jitter:        5 * time.Second,
			When:          func(host laravel.Host) bool { return host.IsServer() },
			Run:           actions.FlushServerReadings,
			RunOnShutdown: true,
		}},
	}
}

// configure names the app after the product, not the framework, on servers
// that leave APP_NAME unset: in the sign-in pages, the tab and every email.
func configure(cfg *config.Config, env *config.Env) {
	cfg.App.Name = env.String("APP_NAME", brand.Name)
	cfg.Mail.FromName = env.String("MAIL_FROM_NAME", cfg.App.Name)
}

func register(app *laravel.Registrar) error {
	env := app.Env()

	app.Mailer("cloudflare", mails.Cloudflare{
		AccountID: env.String("CLOUDFLARE_ACCOUNT_ID"),
		Token:     env.String("CLOUDFLARE_EMAIL_TOKEN"),
	})
	app.Mailer("smtp", mails.SMTP{
		Host:       env.String("MAIL_HOST"),
		Port:       env.Int("MAIL_PORT", 587),
		Username:   env.String("MAIL_USERNAME"),
		Password:   env.String("MAIL_PASSWORD"),
		Encryption: env.Value("MAIL_ENCRYPTION", mails.StartTLS, mails.ParseEncryption),
	})

	// Empty trusts no proxy, so nobody can claim another IP address with
	// X-Forwarded-For. Behind Caddy in Docker it lists the Docker network.
	proxies := env.List("TRUSTED_PROXIES")
	app.Middleware(func(m *laravel.Middleware) {
		m.TrustedProxies = proxies
		m.TrustedHeaders = []string{"X-Forwarded-For", "X-Forwarded-Proto"}
	})

	app.Services(commands.Settings{
		ClickHouseURL: env.String("CLICKHOUSE_URL", analytics.LocalURL),
	})

	return nil
}

func share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{
		"name":      config.From(r).App.Name,
		"status":    r.Session().Get("status"),
		"auth.user": signedIn(r),
	}, nil
}

// signedIn is what every page knows of the person signed in: enough to
// greet them, never their password hash or two-factor state.
func signedIn(r *web.Request) any {
	user := models.CurrentUser(r)
	if user == nil {
		return nil
	}

	return map[string]any{"id": user.ID, "name": user.Name, "email": user.Email}
}
