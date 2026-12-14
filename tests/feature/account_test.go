package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestChangingTheEmailAddressTakesThePassword(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client.Create(factories.User, func(u *models.User) { u.Email = "taken@shop.test" })
	client.Post("/login", credentials(user, "password"))
	me := client.From("/account")

	me.Put("/account/profile", url.Values{"name": {"Ada"}, "email": {user.Email}}).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "name": "Ada"})

	me.Put("/account/profile", url.Values{"name": {"Ada"}, "email": {"ada@shop.test"}}).AssertInvalid("current_password")
	me.Put("/account/profile", url.Values{"name": {"Ada"}, "email": {"taken@shop.test"}, "current_password": {"password"}}).AssertInvalid("email")
	me.Put("/account/profile", url.Values{"name": {"Ada"}, "email": {"Ada@Shop.test"}, "current_password": {"password"}}).AssertRedirectBackWithoutErrors()
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "email": "ada@shop.test"})
}

func TestChangingThePasswordSignsOutOtherDevices(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	laptop, phone := client, client.NewBrowser()
	laptop.Post("/login", credentials(user, "password")).AssertAuthenticated()
	phone.Post("/login", credentials(user, "password")).AssertAuthenticated()

	change := url.Values{"current_password": {"wrong"}, "password": {"a-new-password"}, "password_confirmation": {"a-new-password"}}
	laptop.From("/account").Put("/account/password", change).AssertInvalid("current_password")
	change.Set("current_password", "password")
	laptop.From("/account").Put("/account/password", change).AssertRedirectBackWithoutErrors()

	laptop.Get("/account").AssertOK()
	phone.Get("/account").AssertRedirect("/login")
}

func TestSigningOutOtherDevicesKeepsThisOne(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	laptop, phone := client, client.NewBrowser()
	laptop.Post("/login", credentials(user, "password"))
	phone.Post("/login", credentials(user, "password"))

	laptop.From("/account").DeleteJSON("/account/sessions", map[string]any{"password": "wrong"}).AssertInvalid("password")
	laptop.From("/account").DeleteJSON("/account/sessions", map[string]any{"password": "password"}).AssertValid()

	laptop.Get("/account").AssertOK()
	phone.Get("/account").AssertRedirect("/login")
	phone.Post("/login", credentials(user, "password")).AssertAuthenticatedAs(&user)
}
