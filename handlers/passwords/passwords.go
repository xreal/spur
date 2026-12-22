// Package passwords lets someone who forgot their password set a new one
// from a link sent to their email address.
package passwords

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/attempts"
	"app/models"
)

type forgotPassword struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *forgotPassword) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email))
}

func Request(r *web.Request) *web.Response {
	return inertia.Render("auth/ForgotPassword")
}

// Email answers the same whether or not the address has an account, so
// the form can't tell anyone who uses Spur.
func Email(r *web.Request) *web.Response {
	form, err := r.Validate[forgotPassword]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := rate.Attempt(r, "forgot-password:"+r.IPNetwork(), rate.PerMinute(5)); err != nil {
		return web.Fail(err)
	}

	if err := auth.SendResetLink[models.User](r, form.Email); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "If that address has an account, a reset link is on its way.")
}

type newPassword struct {
	Token    string `json:"token"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *newPassword) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required),
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

func Edit(r *web.Request) *web.Response {
	return inertia.Render("auth/ResetPassword", inertia.Props{
		"token": r.PathValue("token"),
		"email": r.URL.Query().Get("email"),
	})
}

// Update sets the new password and signs the user out everywhere else.
// They sign in afresh, which asks for their second factor if they have one.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[newPassword]()
	if err != nil {
		return web.Fail(err)
	}

	failures := attempts.For(r, "reset-password:"+r.IPNetwork(), "email")
	if err := failures.Attempt(); err != nil {
		return web.Fail(err)
	}

	_, err = auth.ResetPassword[models.User](r, form.Email, form.Token, form.Password)
	if _, badLink := errors.AsType[*web.InputError](err); badLink {
		return web.Invalid("email", "This reset link is invalid or has expired.")
	}
	if err != nil {
		return web.Fail(err)
	}
	if err := failures.Clear(); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("login").With("status", "Your password has been reset. Please sign in.")
}
