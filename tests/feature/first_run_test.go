package feature_test

import (
	"net/http"
	"testing"

	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/tests"
)

func owner(code string) map[string]any {
	return map[string]any{
		"code":                  code,
		"name":                  "Ada Lovelace",
		"email":                 "ada@shop.test",
		"password":              "analytical-engine",
		"password_confirmation": "analytical-engine",
		"team":                  "Lovelace Goods",
	}
}

func withSetupCode(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{"SETUP_CODE": "AB12-CD34-EF56"}))
}

func TestOnlyWhoKnowsTheSetupCodeClaimsTheInstallation(t *testing.T) {
	client := withSetupCode(t)
	client.Get("/setup").AssertOK().AssertInertia("auth/Setup").AssertProp("asksForCode", true)

	client.From("/setup").PostJSON("/setup", owner("")).AssertInvalid("code")
	client.From("/setup").PostJSON("/setup", owner("AB12-CD34-EF57")).AssertInvalid("code")
	client.AssertDatabaseEmpty("users")

	client.From("/setup").PostJSON("/setup", owner("ab12 cd34-ef56")).AssertRedirect("/admin").AssertAuthenticated()
	client.AssertDatabaseCount("users", 1)
}

func TestAnInstallWithoutASetupCodeAsksForNone(t *testing.T) {
	client := tests.New(t)

	client.Get("/setup").AssertOK().AssertProp("asksForCode", false)
	client.From("/setup").PostJSON("/setup", owner("")).AssertRedirect("/admin").AssertAuthenticated()
}

func TestGuessingTheSetupCodeIsThrottled(t *testing.T) {
	client := withSetupCode(t)

	for range 5 {
		client.From("/setup").PostJSON("/setup", owner("WRONG")).AssertInvalid("code")
	}
	client.From("/setup").PostJSON("/setup", owner("AB12-CD34-EF56")).AssertStatus(http.StatusTooManyRequests)
	client.AssertDatabaseEmpty("users")
}

func TestAFreshInstallSendsSignInToTheSetup(t *testing.T) {
	client := tests.New(t)

	client.Get("/login").AssertRedirect("/setup")

	client.Create(factories.User)
	client.Get("/login").AssertOK().AssertInertia("auth/Login")
}
