package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/webtest"

	"app/handlers/api"
	"app/services"
	"app/tests"
)

func TestTheAPIListsOnlyTheKeysSites(t *testing.T) {
	client := tests.New(t)
	_, user := memberOfSecondSite(t, client)
	key := client.WithToken(apiKeyOf(t, client, user))

	key.Get("/api/v1/sites").AssertOK().AssertExactJSON(map[string]any{
		"data": []map[string]any{{"id": 2, "name": "Mine", "currency": "CHF", "timezone": "Europe/Zurich", "role": "admin"}},
	})
}

func TestAnotherSiteIsNotFoundAndNothingOfItIsRead(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	_, user := memberOfSecondSite(t, client)
	key := client.WithToken(apiKeyOf(t, client, user))

	for _, report := range api.Reports {
		key.Get("/api/v1/sites/1/" + report.Name).AssertNotFound().AssertJSONPath("message", "No such site.")
		key.Get("/api/v1/sites/9/" + report.Name).AssertNotFound()
	}
	if len(fake.sites) > 0 {
		t.Fatalf("read sites %v for a stranger to them", fake.sites)
	}
}

func TestTheSummaryReportsThePeriodInTheSitesDaysAndMoneyInMinorUnits(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.December, 12, 23, 30, 0, 0, time.UTC))
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	_, user := memberOfSecondSite(t, client)
	key := client.WithToken(apiKeyOf(t, client, user))

	key.Get("/api/v1/sites/2/summary").AssertOK().
		AssertJSONPath("site.id", 2).
		AssertJSONPath("site.currency", "CHF").
		AssertJSONPath("period", map[string]any{"from": "2026-11-13", "to": "2026-12-12"}).
		AssertJSONPath("data.currency", "CHF").
		AssertJSONPath("data.current.revenue", 200).
		AssertJSONPath("data.current.sales.net", 160)

	key.Get("/api/v1/sites/2/summary?from=2026-12-01&to=2026-12-13").AssertOK().
		AssertJSONPath("period", map[string]any{"from": "2026-12-01", "to": "2026-12-13"})
}

func TestAPeriodTheScreensCouldNotOfferIsRefused(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.December, 12, 23, 30, 0, 0, time.UTC))
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	_, user := memberOfSecondSite(t, client)
	key := client.WithToken(apiKeyOf(t, client, user))

	for _, query := range []string{
		"from=2026-12-07&to=2026-12-01",
		"from=2026-12-01&to=2026-12-14",
		"from=2026-09-14&to=2026-12-13",
		"from=2026-12-01",
	} {
		key.Get("/api/v1/sites/2/summary?" + query).AssertUnprocessable().AssertInvalid("from")
	}
	key.Get("/api/v1/sites/2/summary?from=2026-12-01&to=not-a-date").AssertUnprocessable()
}

func TestTheAPISpeaksSnakeCaseAndChecksItsInputs(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	_, user := memberOfSecondSite(t, client)
	key := client.WithToken(apiKeyOf(t, client, user))

	key.Get("/api/v1/sites/2/searches?zero_results=true&limit=5").AssertOK().
		AssertJSONPath("data.zero_only", true).
		AssertJSONPath("data.terms.0.zero_results", 0).
		AssertJSONMissingPath("data.zeroOnly")
	key.Get("/api/v1/sites/2/sources?by=referrers").AssertOK().
		AssertJSONPath("data.by", "referrers").
		AssertJSONPath("data.rows.0.key", "referrers-2")
	key.Get("/api/v1/sites/2/metric?metric=event_count&event=signup&by=day").AssertOK().
		AssertJSONPath("data.metric", "event_count").
		AssertJSONPath("data.rows.0", map[string]any{"key": "signup", "value": 2})

	key.Get("/api/v1/sites/2/sources?by=planets").AssertUnprocessable().AssertInvalid("by")
	key.Get("/api/v1/sites/2/pages?limit=1000").AssertUnprocessable().AssertInvalid("limit")
	key.Get("/api/v1/sites/2/metric?metric=event_count").AssertUnprocessable().AssertInvalid("event")
	key.Get("/api/v1/sites/2/metric?metric=planets").AssertUnprocessable().AssertInvalid("metric")
	key.Get("/api/v1/sites/2/metric?metric=event_count&event=signup&by=prop").AssertUnprocessable().AssertInvalid("prop")
	key.Get("/api/v1/sites/2/live?from=yesterday").AssertOK().
		AssertJSONPath("data.active", 2).
		AssertJSONMissingPath("period").
		AssertJSONMatches(func(json *webtest.JSON) { json.Has("now").Etc() })
	key.Get("/api/v1/metrics").AssertOK().AssertJSONPath("data.0.id", "net_sales")
}

func TestEachKeyHasItsOwnRateLimit(t *testing.T) {
	client := tests.New(t)
	client.FreezeSecond() // a slow machine must not see the minute refill while it sends 600 requests
	_, user := memberOfSecondSite(t, client)
	busy := client.WithToken(apiKeyOf(t, client, user))
	quiet := client.WithToken(apiKeyOf(t, client, user))

	for range api.RequestsPerMinute {
		busy.Get("/api/v1/sites").AssertOK()
	}
	busy.Get("/api/v1/sites").AssertTooManyRequests().
		AssertHeader("X-RateLimit-Limit", "600").
		AssertHeader("X-RateLimit-Remaining", "0").
		AssertHeaderPresent("Retry-After")
	quiet.Get("/api/v1/sites").AssertOK()

	client.Travel(time.Minute)
	busy.Get("/api/v1/sites").AssertOK()
}
