// Package setup creates the first account of a new installation: its
// owner and their team. Where the installer printed a setup code, only who
// knows it may claim the installation. Once anyone has an account, the
// page is gone, and further people join through their team or the
// user:create command.
package setup

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
)

// FirstRun answers 404 as soon as any user exists, so the page can't hand
// a stranger an account on an installation that is already set up.
type FirstRun struct{}

func (FirstRun) Handle(r *web.Request, next web.Next) *web.Response {
	complete, err := IsComplete(r)
	if err != nil {
		return web.Fail(err)
	}
	if complete {
		return web.Abort(http.StatusNotFound)
	}

	return next(r)
}

// IsComplete reports whether the installation has its first account.
func IsComplete(ctx context.Context) (bool, error) {
	return db.Table("users").Exists(ctx)
}

type owner struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	Team     string `json:"team"`
}

func (f *owner) Rules(r *web.Request) (validation.Rules, error) {
	code := services.From(r).SetupCode

	return validation.For(f,
		rule.Field(&f.Code, rule.When(code != "", rule.Required, rule.Max(64), matches(code))),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
		rule.Field(&f.Team, rule.Required, rule.Max(255)),
	), nil
}

// matches compares in constant time, so the answer's timing gives away
// nothing of the code; it forgives case, spaces and dashes, as people
// retype what a terminal printed.
func matches(code string) validation.Rule {
	want := []byte(normalized(code))

	return rule.Func(func(_ context.Context, field validation.Field) error {
		if subtle.ConstantTimeCompare([]byte(normalized(field.String())), want) != 1 {
			return field.Fail("That is not this server's setup code. Run spur setup-code on the server to see it.")
		}

		return nil
	})
}

func normalized(code string) string {
	return strings.Map(func(c rune) rune {
		if c == '-' || unicode.IsSpace(c) {
			return -1
		}

		return unicode.ToUpper(c)
	}, code)
}

func Show(r *web.Request) *web.Response {
	return inertia.Render("auth/Setup", inertia.Props{"asksForCode": services.From(r).SetupCode != ""})
}

// Store creates the owner under a lock, checking again inside it, so two
// people submitting the form of a fresh installation at the same moment
// can't both become its owner.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[owner]()
	if err != nil {
		return web.Fail(err)
	}

	var user models.User
	err = cache.Lock("setup", 30*time.Second).BlockRun(r, 10*time.Second, func(ctx context.Context) error {
		complete, err := IsComplete(ctx)
		if err != nil {
			return err
		}
		if complete {
			return web.Errorf(http.StatusNotFound, "This installation is already set up.")
		}

		user, err = db.TransactionValue(ctx, func(ctx context.Context) (models.User, error) {
			user, err := actions.CreateUser(ctx, form.Name, form.Email, form.Password)
			if err != nil {
				return user, err
			}

			return user, actions.JoinTeam(ctx, user.ID, form.Team)
		})

		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("dashboard")
}
