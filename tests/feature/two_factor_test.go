package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
	"app/totp"
)

// userWithTwoFactor has two-factor sign-in on, confirmed with the code of
// the current step, and returns their secret and recovery codes.
func userWithTwoFactor(t *testing.T, client *laraveltest.Client) (models.User, string, []string) {
	t.Helper()
	ctx := client.Context()
	user := client.Create(factories.User)
	must(t, actions.StartTwoFactor(ctx, &user))
	user, err := model.Find[models.User](ctx, user.ID)
	must(t, err)

	secret := user.TwoFactorSecret.Value
	code, err := totp.Code(secret, client.Now())
	must(t, err)
	codes, err := actions.ConfirmTwoFactor(ctx, &user, code)
	must(t, err)

	return user, secret, codes
}

func codeAt(t *testing.T, secret string, at time.Time) url.Values {
	t.Helper()
	code, err := totp.Code(secret, at)
	must(t, err)

	return url.Values{"code": {code}}
}

// signInWithRecoveryCode signs a user with two-factor sign-in in through
// the forms, as ActingAs would keep the user as they were before a change.
func signInWithRecoveryCode(t *testing.T, client *laraveltest.Client, user models.User, code string) *laraveltest.Client {
	t.Helper()
	client.Post("/login", credentials(user, "password")).AssertRedirect("/two-factor-challenge")
	client.Post("/two-factor-challenge", url.Values{"code": {code}}).AssertAuthenticatedAs(&user)

	return client.From("/account")
}

func TestAUserTurnsOnTwoFactorWithACodeFromTheirApp(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client.Post("/login", credentials(user, "password")).AssertAuthenticatedAs(&user)
	me := client.From("/account")

	me.Get("/account").AssertOK().AssertInertia("Account").AssertProp("twoFactor.enabled", false).AssertProp("twoFactor.setup", nil)
	me.Post("/account/two-factor", url.Values{"password": {"wrong"}}).AssertInvalid("password")
	me.Post("/account/two-factor", url.Values{"password": {"password"}}).AssertRedirectBackWithoutErrors()

	secret := me.Get("/account").AssertOK().Prop[string]("twoFactor.setup.secret")
	me.Get("/account").AssertProp("twoFactor.setup.uri", totp.URI(config.From(client.Context()).App.Name, user.Email, secret)).AssertProp("twoFactor.enabled", false)
	if qr := me.Get("/account").Prop[string]("twoFactor.setup.qrCode"); !strings.HasPrefix(qr, "<svg") {
		t.Fatalf("the setup shows no QR code to scan: %.60q", qr)
	}

	me.Post("/account/two-factor/confirm", url.Values{"code": {"000000"}}).AssertInvalid("code")
	codes := me.Post("/account/two-factor/confirm", codeAt(t, secret, client.Now())).
		AssertRedirectBackWithoutErrors().Flash[[]string]("recoveryCodes")
	if len(codes) != 8 {
		t.Fatalf("recovery codes = %v, want 8", codes)
	}

	me.Get("/account").AssertProp("twoFactor.enabled", true).AssertProp("twoFactor.setup", nil).AssertProp("twoFactor.recoveryCodesLeft", 8)
}

func TestSigningInWithTwoFactorTakesACodeAfterThePassword(t *testing.T) {
	client := tests.New(t)
	user, secret, _ := userWithTwoFactor(t, client)
	client.Travel(totp.Period)

	client.Post("/login", credentials(user, "password")).AssertRedirect("/two-factor-challenge").AssertGuest()
	client.Get("/two-factor-challenge").AssertOK().AssertInertia("auth/TwoFactorChallenge")
	client.Post("/two-factor-challenge", codeAt(t, secret, client.Now())).AssertRedirect("/admin").AssertAuthenticatedAs(&user)
}

func TestATwoFactorCodeLetsSomeoneInOnlyOnce(t *testing.T) {
	client := tests.New(t)
	user, secret, _ := userWithTwoFactor(t, client)
	client.Travel(totp.Period)
	code := codeAt(t, secret, client.Now())

	client.Post("/login", credentials(user, "password"))
	client.Post("/two-factor-challenge", code).AssertAuthenticatedAs(&user)

	replay := client.NewBrowser()
	replay.Post("/login", credentials(user, "password")).AssertRedirect("/two-factor-challenge")
	replay.From("/two-factor-challenge").Post("/two-factor-challenge", code).
		AssertInvalidMessage("code", "wrong or was already used").AssertGuest()
}

func TestTwoFactorGuessesAreThrottled(t *testing.T) {
	client := tests.New(t)
	user, secret, _ := userWithTwoFactor(t, client)
	client.Travel(totp.Period)

	client.Post("/login", credentials(user, "password"))
	for range 5 {
		client.From("/two-factor-challenge").Post("/two-factor-challenge", url.Values{"code": {"000000"}}).AssertInvalid("code")
	}
	client.From("/two-factor-challenge").Post("/two-factor-challenge", codeAt(t, secret, client.Now())).
		AssertInvalidMessage("code", "Too many attempts").AssertGuest()
}

func TestARecoveryCodeWorksOnce(t *testing.T) {
	client := tests.New(t)
	user, _, codes := userWithTwoFactor(t, client)

	signInWithRecoveryCode(t, client, user, " "+strings.ToUpper(codes[3])+" ")
	client.Get("/account").AssertProp("twoFactor.recoveryCodesLeft", 7)

	again := client.NewBrowser()
	again.Post("/login", credentials(user, "password"))
	again.From("/two-factor-challenge").Post("/two-factor-challenge", url.Values{"code": {codes[3]}}).AssertInvalid("code").AssertGuest()
}

func TestAPendingSignInExpiresAfterFiveMinutes(t *testing.T) {
	client := tests.New(t)
	user, secret, _ := userWithTwoFactor(t, client)

	client.Post("/login", credentials(user, "password")).AssertRedirect("/two-factor-challenge")
	client.Travel(5*time.Minute + time.Second)

	client.Get("/two-factor-challenge").AssertRedirect("/login")
	client.Post("/two-factor-challenge", codeAt(t, secret, client.Now())).AssertRedirect("/login").AssertGuest()
}

func TestRecoveryCodesAreReplacedWithThePassword(t *testing.T) {
	client := tests.New(t)
	user, _, old := userWithTwoFactor(t, client)
	me := signInWithRecoveryCode(t, client, user, old[0])

	me.Post("/account/two-factor/recovery-codes", url.Values{"password": {"wrong"}}).AssertInvalid("password")
	fresh := me.Post("/account/two-factor/recovery-codes", url.Values{"password": {"password"}}).
		AssertRedirectBackWithoutErrors().Flash[[]string]("recoveryCodes")
	if len(fresh) != 8 || fresh[0] == old[0] {
		t.Fatalf("recovery codes %v were not replaced", fresh)
	}

	stranger := client.NewBrowser()
	stranger.Post("/login", credentials(user, "password"))
	stranger.From("/two-factor-challenge").Post("/two-factor-challenge", url.Values{"code": {old[1]}}).AssertInvalid("code")
	stranger.From("/two-factor-challenge").Post("/two-factor-challenge", url.Values{"code": {fresh[1]}}).AssertAuthenticatedAs(&user)
}

func TestTurningTwoFactorOffTakesThePassword(t *testing.T) {
	client := tests.New(t)
	user, _, codes := userWithTwoFactor(t, client)
	me := signInWithRecoveryCode(t, client, user, codes[0])

	me.DeleteJSON("/account/two-factor").AssertInvalid("password")
	me.DeleteJSON("/account/two-factor", map[string]any{"password": "wrong"}).AssertInvalid("password")
	me.DeleteJSON("/account/two-factor", map[string]any{"password": "password"}).AssertValid()

	me.Get("/account").AssertProp("twoFactor.enabled", false)
	client.NewBrowser().Post("/login", credentials(user, "password")).AssertRedirect("/admin").AssertAuthenticatedAs(&user)
}

func TestAnUnconfirmedSetupNeitherProtectsNorNeedsThePasswordToCancel(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client.Post("/login", credentials(user, "password"))
	me := client.From("/account")
	me.Post("/account/two-factor", url.Values{"password": {"password"}}).AssertRedirectBackWithoutErrors()

	client.NewBrowser().Post("/login", credentials(user, "password")).AssertRedirect("/admin")

	me.DeleteJSON("/account/two-factor").AssertValid()
	me.Get("/account").AssertProp("twoFactor.setup", nil)
}
