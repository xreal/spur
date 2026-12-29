package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func credentials(user models.User, password string) url.Values {
	return url.Values{"email": {user.Email}, "password": {password}}
}

func TestTheFirstRunSetsUpTheOwnerAndTheirTeam(t *testing.T) {
	client := tests.New(t)
	client.Get("/setup").AssertOK().AssertInertia("auth/Setup")

	client.Post("/setup", url.Values{
		"name":                  {"Ada Lovelace"},
		"email":                 {"Ada@Shop.test"},
		"password":              {"analytical-engine"},
		"password_confirmation": {"analytical-engine"},
		"team":                  {"Lovelace Goods"},
	}).AssertRedirect("/admin").AssertAuthenticated()

	user, err := db.Table("users").WhereEq("email", "ada@shop.test").First[models.User](client.Context())
	must(t, err)
	organization, err := db.Table("organizations").WhereEq("name", "Lovelace Goods").Value[int64](client.Context(), "id")
	must(t, err)
	client.AssertDatabaseHas("organization_user", db.Values{"user_id": user.ID, "organization_id": organization, "role": "admin"})

	client.NewBrowser().Get("/setup").AssertNotFound()
	client.NewBrowser().Post("/setup", url.Values{"name": {"Mallory"}}).AssertNotFound()
	client.AssertDatabaseCount("users", 1)
}

func TestPeopleSignInAndOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/login").AssertOK().AssertInertia("auth/Login").AssertProp("auth.user", nil)
	client.Post("/login", credentials(user, "password")).AssertRedirect("/admin").AssertAuthenticatedAs(&user)
	client.Get("/account").AssertOK().AssertProp("auth.user", map[string]any{"id": user.ID, "name": user.Name, "email": user.Email})
	client.Get("/login").AssertRedirect("/admin")

	client.Post("/logout", nil).AssertRedirect("/").AssertGuest()
	client.Get("/account").AssertRedirect("/login")
}

func TestSigningOutKeepsOtherRememberedDevicesSignedIn(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	remembered := url.Values{"email": {user.Email}, "password": {"password"}, "remember": {"true"}}

	laptop, phone := client, client.NewBrowser()
	laptop.Post("/login", remembered).AssertAuthenticatedAs(&user).AssertCookiePresent("remember_web")
	phone.Post("/login", remembered).AssertAuthenticatedAs(&user).AssertCookiePresent("remember_web")

	laptop.Post("/logout", nil).AssertRedirect("/").AssertGuest()

	// Travel past the session lifetime so the phone relies on its remember cookie.
	client.Travel(24 * time.Hour)
	laptop.Get("/account").AssertRedirect("/login")
	phone.Get("/account").AssertOK().AssertAuthenticatedAs(&user)
}

func TestGuestsAreSentToSignIn(t *testing.T) {
	client := tests.New(t)

	client.Get("/admin").AssertRedirect("/login")
	client.Get("/admin/2/sales").AssertRedirect("/login")
	client.Get("/account").AssertRedirect("/login")
	client.Get("/two-factor-challenge").AssertRedirect("/login")
}

func TestWrongPasswordsAreThrottled(t *testing.T) {
	for _, tc := range []struct{ name, first, limited, allowed string }{
		{"IPv4 address", "203.0.113.6", "203.0.113.6", "203.0.113.7"},
		{"IPv6 network", "2001:db8:1:2::6", "2001:db8:1:2::7", "2001:db8:1:3::6"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := tests.New(t).From("/login")
			user := client.Create(factories.User)

			for range 5 {
				client.WithIP(tc.first).Post("/login", credentials(user, "wrong")).
					AssertInvalidMessage("email", "do not match").AssertGuest()
			}
			client.WithIP(tc.limited).Post("/login", credentials(user, "password")).
				AssertInvalidMessage("email", "Too many login attempts").AssertGuest()
			client.WithIP(tc.allowed).Post("/login", credentials(user, "password")).AssertAuthenticatedAs(&user)
		})
	}
}

func TestAForgottenPasswordIsResetFromTheEmailedLink(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	user := client.Create(factories.User)
	status := "If that address has an account, a reset link is on its way."

	client.From("/forgot-password").Post("/forgot-password", url.Values{"email": {"nobody@shop.test"}}).
		AssertRedirect("/forgot-password").AssertSessionHas("status", status)
	if len(emails.Queued[auth.ResetPasswordEmail]()) != 0 {
		t.Fatal("an unknown address got an email")
	}

	client.From("/forgot-password").Post("/forgot-password", url.Values{"email": {strings.ToUpper(user.Email)}}).
		AssertRedirect("/forgot-password").AssertSessionHas("status", status)
	sent := emails.Queued[auth.ResetPasswordEmail]()
	if len(sent) != 1 {
		t.Fatalf("sent %d reset emails, want 1", len(sent))
	}
	link, err := url.Parse(sent[0].Mailable.URL)
	must(t, err)
	token := strings.TrimPrefix(link.Path, "/reset-password/")

	client.Get(link.RequestURI()).AssertOK().AssertInertia("auth/ResetPassword").
		AssertProp("token", token).AssertProp("email", user.Email)

	reset := url.Values{
		"token":                 {token},
		"email":                 {user.Email},
		"password":              {"a-new-password"},
		"password_confirmation": {"a-new-password"},
	}
	client.Post("/reset-password", reset).AssertRedirect("/login").AssertSessionHas("status", "Your password has been reset. Please sign in.")
	client.From("/reset-password/"+token).Post("/reset-password", reset).AssertInvalidMessage("email", "invalid or has expired")

	client.From("/login").Post("/login", credentials(user, "password")).AssertInvalid("email")
	client.Post("/login", credentials(user, "a-new-password")).AssertAuthenticatedAs(&user)
}
