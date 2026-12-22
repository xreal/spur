// Package sessions signs people in and out. Someone with two-factor
// sign-in on is signed in only after the second step, in challenge.go.
package sessions

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/attempts"
	"app/handlers/setup"
	"app/models"
)

type login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (f *login) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

// Create asks to sign in; on an installation nobody has claimed yet there
// is no one to sign in as, so it sends the visitor to set it up.
func Create(r *web.Request) *web.Response {
	complete, err := setup.IsComplete(r)
	if err != nil {
		return web.Fail(err)
	}
	if !complete {
		return web.Redirect("/setup")
	}

	return inertia.Render("auth/Login")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[login]()
	if err != nil {
		return web.Fail(err)
	}

	failures := attempts.For(r, "login:"+form.Email+"|"+r.IPNetwork(), "email")
	if err := failures.Attempt(); err != nil {
		return web.Fail(err)
	}

	user, err := auth.Validate[models.User](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Invalid("email", "These credentials do not match our records.")
	}
	if err := failures.Clear(); err != nil {
		return web.Fail(err)
	}

	if user.HasTwoFactor() {
		awaitSecondFactor(r, user, form.Remember)

		return web.RedirectRoute("two-factor.login")
	}
	if err := auth.Login(r, user, form.Remember); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntendedRoute("dashboard")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.LogoutCurrentDevice(r); err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)

	return web.Redirect("/")
}
