package account

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// StartTwoFactor hands out a new secret. It asks for the password, so
// someone at an unlocked laptop can't tie the account to their own phone.
func StartTwoFactor(r *web.Request) *web.Response {
	if _, err := r.Validate[confirmation](); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if user.HasTwoFactor() {
		return web.Invalid("password", "Two-factor sign-in is already on.")
	}
	if err := actions.StartTwoFactor(r, user); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

type code struct {
	Code string `json:"code"`
}

func (f *code) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required, rule.Max(32)))
}

// ConfirmTwoFactor turns two-factor sign-in on and shows the recovery
// codes once, as flash data that the back button can't bring back.
func ConfirmTwoFactor(r *web.Request) *web.Response {
	form, err := r.Validate[code]()
	if err != nil {
		return web.Fail(err)
	}

	codes, err := actions.ConfirmTwoFactor(r, models.CurrentUser(r), form.Code)
	if errors.Is(err, actions.ErrWrongCode) {
		return web.Invalid("code", "That code doesn't match. Check that your phone's clock is right and try the newest code.")
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "recoveryCodes", codes)

	return web.Back().With("status", "Two-factor sign-in is on.")
}

func RegenerateRecoveryCodes(r *web.Request) *web.Response {
	if _, err := r.Validate[confirmation](); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if !user.HasTwoFactor() {
		return web.Invalid("password", "Two-factor sign-in is off.")
	}

	codes, err := actions.RegenerateRecoveryCodes(r, user)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "recoveryCodes", codes)

	return web.Back().With("status", "New recovery codes are ready. The old ones no longer work.")
}

type disable struct {
	Password string `json:"password"`
}

// Turning two-factor sign-in off takes the password; cancelling a setup
// that was never confirmed protects nothing yet, so it doesn't.
func (f *disable) Rules(r *web.Request) (validation.Rules, error) {
	on := models.CurrentUser(r).HasTwoFactor()

	return validation.For(f, rule.Field(&f.Password, rule.When(on, rule.Required, auth.CurrentPassword))), nil
}

func DisableTwoFactor(r *web.Request) *web.Response {
	if _, err := r.Validate[disable](); err != nil {
		return web.Fail(err)
	}
	if err := actions.DisableTwoFactor(r, models.CurrentUser(r).ID); err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", "Two-factor sign-in is off.")
}
