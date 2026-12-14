package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestUserCreateAddsAnAdminToANewOrAnExistingTeam(t *testing.T) {
	client := tests.New(t)
	must(t, db.Table("organizations").Insert(client.Context(), db.Values{"id": 7, "name": "Lovelace Goods"}))

	client.Command("user:create --name=Ada --email=Ada@Shop.test --password=analytical --team=\"Lovelace Goods\"").
		AssertSuccessful().AssertErrorOutputContains("Created ada@shop.test as an admin of Lovelace Goods.")
	client.Command("user:create --team=Babbage",
		laraveltest.Answer("What is the user's name?", "Charles"),
		laraveltest.Answer("What is their email address?", "charles@shop.test"),
		laraveltest.Answer("Choose a password (at least 8 characters)", "difference"),
	).AssertSuccessful()

	ada, err := db.Table("users").WhereEq("email", "ada@shop.test").Value[int64](client.Context(), "id")
	must(t, err)
	client.AssertDatabaseHas("organization_user", db.Values{"user_id": ada, "organization_id": 7, "role": "admin"})
	client.AssertDatabaseCount("organizations", 2)
	client.Post("/login", map[string][]string{"email": {"charles@shop.test"}, "password": {"difference"}}).AssertAuthenticated()
}

func TestUserCreateRefusesATakenEmailOrAShortPassword(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User, func(u *models.User) { u.Email = "ada@shop.test" })

	client.Command("user:create --name=Ada --email=ada@shop.test --password=analytical").AssertFailed().AssertErrorOutputContains("taken")
	client.Command("user:create --name=Ada --email=new@shop.test --password=short").AssertFailed()
	client.AssertDatabaseCount("users", 1)
}

func TestDisablingTwoFactorFromTheServerLetsALockedOutUserBackIn(t *testing.T) {
	client := tests.New(t)
	user, _, _ := userWithTwoFactor(t, client)

	client.Command("user:disable-2fa nobody@shop.test").AssertFailed()
	client.Command("user:disable-2fa " + user.Email).AssertSuccessful()

	client.Post("/login", credentials(user, "password")).AssertRedirect("/admin").AssertAuthenticatedAs(&user)
}
