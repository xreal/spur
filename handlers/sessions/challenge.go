package sessions

import (
	"errors"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/attempts"
	"app/models"
)

// A correct password buys five minutes to type the second factor. The
// session keeps only who is signing in and since when, never the password.
const (
	pendingKey = "login.pending"
	pendingFor = 5 * time.Minute
)

type pending struct {
	UserID   int64     `json:"user_id"`
	Since    time.Time `json:"since"`
	Remember bool      `json:"remember"`
}

func awaitSecondFactor(r *web.Request, user *models.User, remember bool) {
	r.Session().Put(pendingKey, pending{UserID: user.ID, Since: date.Now(r), Remember: remember})
}

func pendingLogin(r *web.Request) (pending, bool) {
	login, ok := r.Session().Value[pending](pendingKey)
	if !ok || date.Now(r).Sub(login.Since) > pendingFor {
		return pending{}, false
	}

	return login, true
}

func ShowChallenge(r *web.Request) *web.Response {
	if _, ok := pendingLogin(r); !ok {
		return web.RedirectRoute("login")
	}

	return inertia.Render("auth/TwoFactorChallenge")
}

type challenge struct {
	Code string `json:"code"`
}

func (f *challenge) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required, rule.Max(32)))
}

func PassChallenge(r *web.Request) *web.Response {
	login, ok := pendingLogin(r)
	if !ok {
		return startOver(r)
	}
	form, err := r.Validate[challenge]()
	if err != nil {
		return web.Fail(err)
	}

	failures := attempts.For(r, "two-factor:"+strconv.FormatInt(login.UserID, 10), "code")
	if err := failures.Check(); err != nil {
		return web.Fail(err)
	}

	user, err := model.Find[models.User](r, login.UserID)
	if db.IsNotFound(err) {
		return startOver(r)
	}
	if err != nil {
		return web.Fail(err)
	}

	err = actions.PassTwoFactor(r, &user, form.Code)
	if errors.Is(err, actions.ErrWrongCode) {
		return web.Fail(failures.Fail("This code is wrong or was already used."))
	}
	if err != nil {
		return web.Fail(err)
	}

	r.Session().Forget(pendingKey)
	if err := failures.Clear(); err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, login.Remember); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntendedRoute("dashboard")
}

func startOver(r *web.Request) *web.Response {
	r.Session().Forget(pendingKey)

	return web.RedirectRoute("login").With("status", "Your sign-in timed out. Please enter your password again.")
}
