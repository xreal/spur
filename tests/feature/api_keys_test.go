package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/pkg/brand"
	"app/tests"
)

type shownToken struct {
	ID    int64  `json:"id"`
	Value string `json:"value"`
}

// apiKeyOf gives user a key that never expires and returns its token.
func apiKeyOf(t *testing.T, client *laraveltest.Client, user models.User) string {
	t.Helper()
	token := models.NewAPIToken()
	must(t, model.Create(client.Context(), &models.APIKey{UserID: user.ID, Name: "Script", TokenHash: models.HashAPIToken(token)}))

	return token
}

func TestAKeysTokenIsShownOnceAndOnlyItsHashIsKept(t *testing.T) {
	client := tests.New(t)
	client.Get("/account/api-keys").AssertRedirect("/login")
	member, user := memberOfSecondSite(t, client)

	created := member.From("/account/api-keys").Post("/account/api-keys", url.Values{"name": {"Reporting"}, "days": {"30"}}).AssertOK()
	token := created.Flash[shownToken]("token")
	if !strings.HasPrefix(token.Value, brand.TokenPrefix) || len(token.Value) < 40 {
		t.Fatalf("token %q is not a long token behind %q", token.Value, brand.TokenPrefix)
	}

	key, err := model.Find[models.APIKey](client.Context(), token.ID)
	must(t, err)
	if key.TokenHash != models.HashAPIToken(token.Value) || key.UserID != user.ID {
		t.Fatalf("key %+v does not keep the hash of its token for its user", key)
	}
	client.AssertDatabaseMissing("api_keys", db.Values{"token_hash": token.Value})
	if key.ExpiresAt == nil || key.ExpiresAt.Sub(client.Now()) < 29*24*time.Hour {
		t.Fatalf("a 30-day key expires at %v", key.ExpiresAt)
	}

	member.Get("/account/api-keys").AssertOK().AssertInertia("ApiKeys").
		AssertFlashMissing("token").
		AssertProp("keys.0.name", "Reporting").
		AssertPropMissing("keys.0.tokenHash")

	client.WithToken(token.Value).Get("/api/v1/sites").AssertOK()
}

func TestRevokedExpiredAndMissingKeysAreUnauthorized(t *testing.T) {
	client := tests.New(t)
	member, user := memberOfSecondSite(t, client)
	token := apiKeyOf(t, client, user)

	client.Get("/api/v1/sites").AssertUnauthorized()
	client.WithToken("spur_unknown").Get("/api/v1/sites").AssertUnauthorized()
	client.WithToken(token).Get("/api/v1/sites").AssertOK()

	key, err := model.Query[models.APIKey]().WhereEq("user_id", user.ID).First(client.Context())
	must(t, err)
	member.From("/account/api-keys").Delete("/account/api-keys/" + strconv.FormatInt(key.ID, 10)).AssertOK()
	client.WithToken(token).Get("/api/v1/sites").AssertUnauthorized()

	expiring := models.NewAPIToken()
	must(t, model.Create(client.Context(), &models.APIKey{
		UserID: user.ID, Name: "Short", TokenHash: models.HashAPIToken(expiring), ExpiresAt: new(client.Now().Add(time.Hour)),
	}))
	client.WithToken(expiring).Get("/api/v1/sites").AssertOK()
	client.Travel(time.Hour)
	client.WithToken(expiring).Get("/api/v1/sites").AssertUnauthorized()
}

func TestAKeyIsRevokedOnlyByItsOwner(t *testing.T) {
	client := tests.New(t)
	_, owner := memberOfSecondSite(t, client)
	apiKeyOf(t, client, owner)
	key, err := model.Query[models.APIKey]().WhereEq("user_id", owner.ID).First(client.Context())
	must(t, err)

	stranger := client.Create(factories.User)
	client.ActingAs(&stranger).Delete("/account/api-keys/" + strconv.FormatInt(key.ID, 10)).AssertNotFound()
	client.AssertModelExists(&key)
}

func TestAKeyNotesWhenItWasLastUsedAtMostOnceAMinute(t *testing.T) {
	client := tests.New(t)
	client.FreezeSecond()
	_, user := memberOfSecondSite(t, client)
	token := apiKeyOf(t, client, user)
	lastUsed := func() time.Time {
		key, err := model.Query[models.APIKey]().WhereEq("user_id", user.ID).First(client.Context())
		must(t, err)
		if key.LastUsedAt == nil {
			t.Fatal("the key was used but notes no use")
		}
		return key.LastUsedAt.UTC()
	}

	client.WithToken(token).Get("/api/v1/sites").AssertOK()
	first := lastUsed()
	client.Travel(30 * time.Second)
	client.WithToken(token).Get("/api/v1/sites").AssertOK()
	if got := lastUsed(); !got.Equal(first) {
		t.Fatalf("a use 30 seconds later moved the last use to %v", got)
	}
	client.Travel(31 * time.Second)
	client.WithToken(token).Get("/api/v1/sites").AssertOK()
	if got := lastUsed(); !got.After(first) {
		t.Fatalf("a use a minute later kept the last use at %v", got)
	}
}
