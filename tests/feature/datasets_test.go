package feature_test

import (
	"net/url"
	"reflect"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/datasets"
	"app/models"
	"app/services"
	"app/tests"
)

func csvFile(content string) webtest.File {
	return webtest.File{Field: "file", Name: "spend.csv", Content: []byte(content)}
}

func november(day int) date.Date {
	return date.Date{Year: 2026, Month: time.November, Day: day}
}

func TestAnAdminsSecondImportBooksOnlyWhatChanged(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	manager, _ := memberOfSecondSite(t, client)
	upload := func(content string) *webtest.Response {
		return manager.From("/admin/2/data").Upload("/admin/2/data/ad_spend/imports", url.Values{"channel": {"paid_search"}}, csvFile(content))
	}

	upload("Day;Campaign;Cost\n01.11.2026;Winter;1.200,50\n02.11.2026;Winter;80\n02.11.2026;;20\n").AssertRedirectBackWithoutErrors()
	upload("date,campaign,spend\n2026-11-01,winter,1200.50\n2026-11-02,winter,95\n2026-11-02,,0\n").AssertRedirectBackWithoutErrors()
	must(t, actions.FlushDatasets(client.Context()))

	// CHF has two decimals; the campaign is matched without regard to case.
	client.AssertDatabaseHas("dataset_rows", db.Values{"site_id": 2, "dataset": "ad_spend", "channel": "paid_search", "key": "winter", "value": 120050})
	client.AssertDatabaseHas("dataset_rows", db.Values{"site_id": 2, "dataset": "ad_spend", "key": "winter", "value": 9500})
	client.AssertDatabaseMissing("dataset_rows", db.Values{"site_id": 2, "dataset": "ad_spend", "key": ""})

	same(t, "deltas", fake.deltas, []datasets.Delta{
		{SiteID: 2, Dataset: datasets.AdSpend, Day: november(1), Channel: "paid_search", Key: "winter", Value: 120050, Entries: 1},
		{SiteID: 2, Dataset: datasets.AdSpend, Day: november(2), Channel: "paid_search", Key: "winter", Value: 8000, Entries: 1},
		{SiteID: 2, Dataset: datasets.AdSpend, Day: november(2), Channel: "paid_search", Value: 2000, Entries: 1},
		// The retake: the unchanged row books nothing, the corrected one its
		// difference, the emptied one takes its value back.
		{SiteID: 2, Dataset: datasets.AdSpend, Day: november(2), Channel: "paid_search", Key: "winter", Value: 1500},
		{SiteID: 2, Dataset: datasets.AdSpend, Day: november(2), Channel: "paid_search", Value: -2000, Entries: -1},
	})
	if unflushed, _ := db.Table("dataset_outbox").WhereNull("flushed_at").Count(client.Context()); unflushed != 0 {
		t.Fatalf("%d imports are still to flush", unflushed)
	}

	manager.Get("/admin/2/data").AssertOK().AssertInertia("Data").
		AssertProp("datasets.0", map[string]any{
			"kind": "ad_spend", "columns": []string{"date", "spend", "channel", "campaign"},
			"rows": 2, "keys": 1, "firstDay": "2026-11-01", "lastDay": "2026-11-02",
		}).
		AssertProp("imports.0.lines", 3).
		AssertProp("imports.0.changed", 2).
		AssertProp("imports.0.source", "upload").
		AssertProp("imports.0.name", "spend.csv")
}

func TestAFileWithOneBadLineImportsNothing(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	manager, _ := memberOfSecondSite(t, client)

	manager.From("/admin/2/data").
		Upload("/admin/2/data/ad_spend/imports", nil, csvFile("date,channel,spend\n2026-11-01,paid_search,10\n2026-11-02,billboards,10\n")).
		AssertRedirectBackWithErrors("file")
	manager.From("/admin/2/data").
		Upload("/admin/2/data/product_costs/imports", nil, csvFile("article;price\nA;10\n")).
		AssertRedirectBackWithErrors("file")

	client.AssertDatabaseCount("dataset_rows", 0)
	client.AssertDatabaseCount("dataset_imports", 0)
}

func TestAnAdminEmptiesAStretchOfDays(t *testing.T) {
	client := tests.New(t)
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	manager, _ := memberOfSecondSite(t, client)
	manager.From("/admin/2/data").
		Upload("/admin/2/data/targets/imports", nil, csvFile("month,net_sales,orders\n2026-11,50000,1000\n2026-12,60000,\n")).
		AssertRedirectBackWithoutErrors()

	manager.From("/admin/2/data").
		DeleteJSON("/admin/2/data/targets", map[string]any{"from": "2026-12-31", "to": "2026-12-01"}).
		AssertInvalid("to")
	manager.From("/admin/2/data").
		DeleteJSON("/admin/2/data/targets", map[string]any{"from": "2026-12-01", "to": "2026-12-31"}).
		AssertValid()

	client.AssertDatabaseCount("dataset_rows", 2)
	client.AssertDatabaseMissing("dataset_rows", db.Values{"site_id": 2, "day": "2026-12-01"})
	client.AssertDatabaseHas("dataset_imports", db.Values{"site_id": 2, "source": "clear", "changed": 1})
}

func TestMembersSeeTheDataButOnlyAdminsChangeIt(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	_, _ = memberOfSecondSite(t, client)
	member := memberOfSiteTwo(t, client)

	member.Get("/admin/2/data").AssertOK().AssertInertia("Data").
		AssertDeferredIn("coverage", "coverage").
		LoadDeferredProps().
		AssertProp("coverage.units", 2)
	member.From("/admin/2/data").Upload("/admin/2/data/targets/imports", nil, csvFile("month,orders\n2026-11,10\n")).AssertForbidden()
	member.From("/admin/2/data").DeleteJSON("/admin/2/data/targets", map[string]any{"from": "2026-11-01", "to": "2026-11-30"}).AssertForbidden()
	member.Get("/admin/1/data").AssertNotFound()
}

func TestOnlyAKeyMadeToImportWritesAndOnlyToSitesItsUserManages(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	_, user := memberOfSecondSite(t, client)
	rows := map[string]any{"rows": []map[string]any{
		{"date": "2026-11-01", "campaign": "Winter", "spend": 12.5},
		{"date": "2026-11-02", "campaign": "Winter", "spend": "1,250.00"},
	}, "channel": "paid_social"}

	reader := client.WithToken(apiKeyOf(t, client, user))
	reader.PutJSON("/api/v1/sites/2/datasets/ad_spend", rows).AssertForbidden()

	token := models.NewAPIToken()
	must(t, model.Create(client.Context(), &models.APIKey{UserID: user.ID, Name: "Ads sync", TokenHash: models.HashAPIToken(token), CanImport: true}))
	importer := client.WithToken(token)

	importer.PutJSON("/api/v1/sites/2/datasets/ad_spend", rows).AssertOK().
		AssertJSONPath("data.changed", 2).
		AssertJSONPath("data.first_day", "2026-11-01")
	client.AssertDatabaseHas("dataset_rows", db.Values{"site_id": 2, "channel": "paid_social", "key": "winter", "value": 125000})
	client.AssertDatabaseHas("dataset_imports", db.Values{"site_id": 2, "source": "api", "name": "Ads sync"})

	importer.PutJSON("/api/v1/sites/1/datasets/ad_spend", rows).AssertNotFound()
	importer.PutJSON("/api/v1/sites/2/datasets/planets", rows).AssertNotFound()
	importer.PutJSON("/api/v1/sites/2/datasets/ad_spend", map[string]any{"rows": []map[string]any{
		{"date": "2026-11-03", "channel": "paid_search", "spend": 1},
		{"date": "2026-11-03", "spend": 1},
	}}).AssertUnprocessable().AssertInvalid("rows.1")

	importer.DeleteJSON("/api/v1/sites/2/datasets/ad_spend?from=2026-11-02&to=2026-11-30").AssertOK().
		AssertJSONPath("data.changed", 1)
	client.AssertDatabaseCount("dataset_rows", 1)
}

// memberOfSiteTwo signs in a plain member of site 2, who reads its screens
// but changes nothing a team shares.
func memberOfSiteTwo(t *testing.T, client *laraveltest.Client) *laraveltest.Client {
	t.Helper()
	user := client.Create(factories.User)
	must(t, db.Table("organization_user").Insert(client.Context(), db.Values{"organization_id": 2, "user_id": user.ID, "role": "member"}))

	return client.ActingAs(&user)
}

func same[T any](t *testing.T, what string, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s =\n %+v\nwant\n %+v", what, got, want)
	}
}
