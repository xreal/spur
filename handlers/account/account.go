// Package account is the signed-in person's own page: who they are, how
// they sign in and where they are signed in.
package account

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type twoFactor struct {
	Enabled           bool                    `json:"enabled"`
	Setup             *actions.TwoFactorSetup `json:"setup"`
	RecoveryCodesLeft int                     `json:"recoveryCodesLeft"`
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	state := twoFactor{Enabled: user.HasTwoFactor()}
	switch {
	case state.Enabled && user.TwoFactorRecoveryCodes != nil:
		state.RecoveryCodesLeft = len(user.TwoFactorRecoveryCodes.Value)
	case !state.Enabled && user.TwoFactorSecret != nil:
		setup, err := actions.SetupOf(r, user)
		if err != nil {
			return web.Fail(err)
		}
		state.Setup = &setup
	}

	return inertia.Render("Account", inertia.Props{"twoFactor": state})
}

type profile struct {
	Name            string `json:"name"`
	Email           string `json:"email" transform:"lowercase"`
	CurrentPassword string `json:"current_password"`
}

// A new email address receives reset links from now on, so changing it
// takes the password, as changing the password does.
func (f *profile) Rules(r *web.Request) (validation.Rules, error) {
	user := models.CurrentUser(r)

	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]().Ignore(user)),
		rule.Field(&f.CurrentPassword, rule.When(f.Email != user.Email, rule.Required, auth.CurrentPassword)),
	), nil
}

func UpdateProfile(r *web.Request) *web.Response {
	form, err := r.Validate[profile]()
	if err != nil {
		return web.Fail(err)
	}

	err = model.Update(r, models.CurrentUser(r), db.Values{"name": form.Name, "email": form.Email})
	if db.IsUniqueViolation(err) {
		return web.Invalid("email", "The email has already been taken.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "Profile saved.")
}

type newPassword struct {
	CurrentPassword string `json:"current_password"`
	Password        string `json:"password"`
}

func (f *newPassword) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

// UpdatePassword keeps this device signed in and signs out every other.
func UpdatePassword(r *web.Request) *web.Response {
	form, err := r.Validate[newPassword]()
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.UpdatePassword(r, form.Password); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "Password changed. Your other devices are signed out.")
}

type confirmation struct {
	Password string `json:"password"`
}

func (f *confirmation) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Password, rule.Required, auth.CurrentPassword))
}

type signOutOtherDevices struct {
	Password string `json:"password"`
}

func (f *signOutOtherDevices) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Password, rule.Required))
}

func SignOutOtherDevices(r *web.Request) *web.Response {
	form, err := r.Validate[signOutOtherDevices]()
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.LogoutOtherDevices(r, form.Password); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "You're signed out on your other devices.")
}
