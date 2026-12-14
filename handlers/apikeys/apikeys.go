// Package apikeys lets a user make keys for the API and MCP, which read
// the sites the user can see and, if made to, import the figures of the
// sites the user manages, and revoke them.
package apikeys

import (
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/api"
	"app/models"
)

// MaxKeys keeps a user's keys a list they can still review.
const MaxKeys = 20

// Lifetimes are the days a new key may live; 0 keeps it until revoked.
var Lifetimes = []int{0, 30, 90, 365}

type KeyForm struct {
	Name      string `json:"name"`
	Days      int    `json:"days"`
	CanImport bool   `json:"canImport"`
}

func (f *KeyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(64)),
		rule.Field(&f.Days, rule.In(Lifetimes...)),
	)
}

func Index(r *web.Request) *web.Response {
	keys, err := keysOf(models.CurrentUser(r)).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("ApiKeys", inertia.Props{
		"keys":              keys,
		"lifetimes":         Lifetimes,
		"maxKeys":           MaxKeys,
		"requestsPerMinute": api.RequestsPerMinute,
	})
}

// Store makes a key and shows its token this once: only its hash stays.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[KeyForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	count, err := keysOf(user).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if count >= MaxKeys {
		return web.Invalid("name", fmt.Sprintf("Keep at most %d keys; revoke one first.", MaxKeys))
	}

	token := models.NewAPIToken()
	key := models.APIKey{UserID: user.ID, Name: form.Name, TokenHash: models.HashAPIToken(token), CanImport: form.CanImport}
	if form.Days > 0 {
		key.ExpiresAt = new(date.Now(r).AddDate(0, 0, form.Days))
	}
	if err := model.Create(r, &key); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "token", map[string]any{"id": key.ID, "value": token})

	return web.Back()
}

// Destroy revokes one of the user's keys; any other is a 404.
func Destroy(r *web.Request) *web.Response {
	key, err := keysOf(models.CurrentUser(r)).FromRoute(r, "key")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &key); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func keysOf(user *models.User) *model.Builder[models.APIKey] {
	return model.Query[models.APIKey]().WhereEq("user_id", user.ID)
}
