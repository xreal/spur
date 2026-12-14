package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
	"app/tests"
)

const png = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"

func TestAMemberSeesAReferrersIconFetchedOnceAndKeptOnDisk(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	icons := httpclienttest.New(client).Respond("icons.duckduckgo.com/ip3/houzz.com.ico", httpclienttest.Text(png))
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/favicons/www.houzz.com").AssertOK().
		AssertHeader("Content-Type", "image/png").
		AssertHeader("Cache-Control", "private, max-age=604800").
		AssertHeader("X-Content-Type-Options", "nosniff").
		AssertSee("PNG")
	member.Get("/admin/2/favicons/houzz.com").AssertOK()

	icons.AssertSentCount(1)
	icons.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://icons.duckduckgo.com/ip3/houzz.com.ico"
	})
	client.Disk("local").AssertContents("favicons/houzz.com", png)
}

func TestAStaleIconIsFetchedAgainAndStillShownWhileTheServiceIsAway(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	icons := httpclienttest.New(client).Respond("icons.duckduckgo.com/*", httpclienttest.NewSequence(
		httpclienttest.Text(png),
		httpclienttest.FailedConnection(),
	))
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/favicons/houzz.com").AssertOK()
	client.Travel(31 * 24 * time.Hour)
	member.Get("/admin/2/favicons/houzz.com").AssertOK().AssertHeader("Content-Type", "image/png")

	icons.AssertSentCount(2)
}

func TestAHostWithoutAnIconIsNotFoundAndNotAskedAboutAgainForAWeek(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	icons := httpclienttest.New(client).Respond("icons.duckduckgo.com/*", httpclienttest.Status(404))
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/favicons/unknown.example").AssertNotFound().AssertHeader("Cache-Control", "private, max-age=86400")
	member.Get("/admin/2/favicons/unknown.example").AssertNotFound()
	icons.AssertSentCount(1)

	client.Travel(8 * 24 * time.Hour)
	member.Get("/admin/2/favicons/unknown.example").AssertNotFound()
	icons.AssertSentCount(2)
}

func TestOnlyRasterImagesAreServedAsIcons(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	httpclienttest.New(client).Respond("icons.duckduckgo.com/*", httpclienttest.Text(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/favicons/evil.example").AssertNotFound()
	client.Disk("local").AssertContents("favicons/evil.example", "")
}

func TestAFailingServiceIsNoMissingIcon(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	icons := httpclienttest.New(client).Respond("icons.duckduckgo.com/*", httpclienttest.Status(503))
	member, _ := memberOfSecondSite(t, client)

	member.Get("/admin/2/favicons/houzz.com").AssertStatus(502).AssertHeader("Cache-Control", "no-store")
	member.Get("/admin/2/favicons/houzz.com").AssertStatus(502)

	icons.AssertSentCount(2)
	client.Disk("local").AssertMissing("favicons/houzz.com")
}

func TestOnlyPublicHostNamesAreAskedFor(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	icons := httpclienttest.New(client)
	member, _ := memberOfSecondSite(t, client)

	for _, host := range []string{"localhost", "printer.local", "metadata.internal", "10.0.0.1", "127.0.0.1", "com", "-bad.example", "a..example", "shop_name.example", "%2e%2e"} {
		member.Get("/admin/2/favicons/" + host).AssertNotFound()
	}

	icons.AssertNothingSent()
}

func TestIconsAreForMembersOfTheSiteAndLiveShareLinksOnly(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	httpclienttest.New(client).Respond("icons.duckduckgo.com/*", httpclienttest.Text(png))
	member, _ := memberOfSecondSite(t, client)
	link := models.ShareLink{SiteID: 2, Token: models.NewShareToken(), Screens: db.NewJSON([]models.Screen{models.SalesScreen}), ExpiresAt: new(client.Now().Add(time.Hour))}
	must(t, model.Create(client.Context(), &link))

	client.Get("/admin/2/favicons/houzz.com").AssertRedirect("/login")
	member.Get("/admin/1/favicons/houzz.com").AssertNotFound()
	client.Get("/share/" + link.Token + "/favicons/houzz.com").AssertOK().AssertHeader("Content-Type", "image/png")
	client.Get("/share/UNKNOWNTOKEN/favicons/houzz.com").AssertNotFound()

	client.Travel(time.Hour)
	client.Get("/share/" + link.Token + "/favicons/houzz.com").AssertNotFound()
}

func TestWithoutFetchingOnlyIconsAlreadyOnDiskAreShown(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk(), laraveltest.Env(map[string]string{"FAVICONS_FETCH": "false"}))
	icons := httpclienttest.New(client)
	member, _ := memberOfSecondSite(t, client)
	must(t, client.Disk("local").Put(client.Context(), "favicons/houzz.com", []byte(png)))

	member.Get("/admin/2/favicons/houzz.com").AssertOK()
	member.Get("/admin/2/favicons/pinterest.com").AssertNotFound()

	icons.AssertNothingSent()
}
