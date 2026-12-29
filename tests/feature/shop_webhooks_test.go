package feature_test

import (
	"archive/zip"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/pkg/events"
	"app/services"
	"app/tests"
	"app/webhooks/signature"
)

const orderMessage = `{"type":"order","order":"10042","time":"2026-12-15T10:00:00Z","currency":"EUR","total":11900,"tax":1900,"shipping":0}`

const shopifyOrder = `{"id":5001,"created_at":"2026-12-15T10:00:00Z","currency":"EUR","taxes_included":true,"test":false,"financial_status":"paid",
	"total_price":"119.00","subtotal_price":"119.00","total_line_items_price":"119.00","total_tax":"19.00",
	"email":"buyer@example.com","customer":{"id":4242,"email":"buyer@example.com","first_name":"Erika"},"shipping_address":{"address1":"Musterweg 1"}}`

func TestAnotherShopsOrdersAreBookedOnceEach(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)
	for _, system := range []string{"orders", "shopware"} {
		secret := connect(t, admin, system, nil)

		sendMessage(client, system, secret, "evt_1", orderMessage).AssertNoContent()
		sendMessage(client, system, secret, "evt_1", orderMessage).AssertNoContent()

		sendMessage(client, system, secret, "evt_2", strings.Replace(orderMessage, `"total"`, `"email":"buyer@example.com","total"`, 1)).
			AssertUnprocessable().AssertJSONPath("error", "/email is not a field of an order message")
		sendMessage(client, system, signature.NewSecret(), "evt_3", orderMessage).AssertUnauthorized()
	}

	client.AssertDatabaseCount("webhook_outbox", 2)
}

func TestAShopifyOrderIsBookedWithoutItsBuyer(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)
	connect(t, admin, "shopify", map[string]any{"secret": "shpss_0123456789abcdef"})

	sendShopify(client, "orders/create", shopifyOrder).AssertNoContent()
	sendShopify(client, "orders/create", shopifyOrder).AssertNoContent()
	sendShopify(client, "orders/create", strings.NewReplacer(`"id":5001`, `"id":5002`, `"test":false`, `"test":true`).Replace(shopifyOrder)).AssertNoContent()
	sendShopify(client, "orders/create", `{"id":5003}`).AssertNoContent()

	rows, err := db.Table("webhook_outbox").Pluck[string](client.Context(), "entries")
	must(t, err)
	if len(rows) != 1 {
		t.Fatalf("booked %d orders, want the live one once", len(rows))
	}
	for _, personal := range []string{"buyer@example.com", "Erika", "Musterweg", "4242"} {
		if strings.Contains(rows[0], personal) {
			t.Errorf("stored %q of the buyer", personal)
		}
	}
	var entries []events.OrderLedgerEntry
	must(t, json.Unmarshal([]byte(rows[0]), &entries))
	if entries[0].SiteID != 2 || entries[0].NetCents != 10000 || entries[0].CustomerHash == 0 {
		t.Errorf("booked %+v", entries[0])
	}
}

func TestAShopNotConnectedSendsNothing(t *testing.T) {
	client := tests.New(t)
	admin, _ := memberOfSecondSite(t, client)
	secret := connect(t, admin, "orders", nil)

	sendMessage(client, "shopware", secret, "evt_1", orderMessage).AssertNotFound()
	client.AssertDatabaseEmpty("webhook_outbox")
}

func TestAnAdminConnectsAndDisconnectsAShop(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Analytics = &fakeAnalytics{}
	admin, user := memberOfSecondSite(t, client)

	admin.PutJSON("/admin/2/shops/shopify", map[string]any{"secret": "short"}).AssertInvalid("secret")
	admin.PutJSON("/admin/2/shops/shopify", map[string]any{"secret": "shpss_0123456789abcdef"})
	admin.PutJSON("/admin/2/shops/orders", nil)
	page := admin.Get("/admin/2/connect").AssertOK().
		AssertProp("shops.shopify", map[string]any{"url": "http://example.com/webhooks/shopify/mine", "connected": true}).
		AssertProp("shops.shopware", map[string]any{"url": "http://example.com/webhooks/shopware/mine", "connected": false})
	secret := page.Prop[string]("shops.orders.secret")

	admin.PutJSON("/admin/2/shops/orders", nil)
	admin.Get("/admin/2/connect").AssertProp("shops.orders.secret", secret)
	if stored, _ := db.Table("webhook_endpoints").WhereEq("provider", "orders").Pluck[string](client.Context(), "secret"); stored[0] == secret {
		t.Error("the secret is stored in the clear")
	}

	_, err := db.Table("organization_user").WhereEq("user_id", user.ID).Update(client.Context(), db.Values{"role": "member"})
	must(t, err)
	admin.Get("/admin/2/connect").AssertPropMissing("shops.orders.secret")
	admin.PutJSON("/admin/2/shops/shopware", nil).AssertForbidden()
	admin.DeleteJSON("/admin/2/shops/orders", nil).AssertForbidden()
	admin.Get("/admin/2/shopware-plugin").AssertForbidden()

	_, err = db.Table("organization_user").WhereEq("user_id", user.ID).Update(client.Context(), db.Values{"role": "admin"})
	must(t, err)
	admin.DeleteJSON("/admin/2/shops/orders", nil)
	client.AssertDatabaseMissing("webhook_endpoints", db.Values{"provider": "orders"})
}

func TestTheShopwarePluginComesSetUpForItsSite(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).IngestURL = "https://in.mine.test"
	admin, _ := memberOfSecondSite(t, client)
	secret := connect(t, admin, "shopware", nil)

	response := admin.Get("/admin/2/shopware-plugin").AssertOK()
	content := []byte(response.Body)
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	must(t, err)

	file, err := archive.Open("SpurConnect/src/Resources/config/config.xml")
	must(t, err)
	config, err := io.ReadAll(file)
	must(t, err)
	for _, setting := range []string{"http://example.com/webhooks/shopware/mine", secret, "https://in.mine.test/s.js", "<defaultValue>mine</defaultValue>"} {
		if !strings.Contains(string(config), setting) {
			t.Errorf("the plugin's settings miss %s", setting)
		}
	}
}

// connect lets an admin of site 2 connect the system and returns the secret
// its shop signs with.
func connect(t *testing.T, admin *laraveltest.Client, system string, form map[string]any) string {
	t.Helper()
	admin.From("/admin/2/connect").PutJSON("/admin/2/shops/"+system, form).AssertRedirectBackWithoutErrors()
	endpoint, err := model.Query[models.WebhookEndpoint]().WhereEq("provider", system).First(admin.Context())
	must(t, err)

	return endpoint.Secret.Value
}

func sendMessage(client *laraveltest.Client, system, secret, id, body string) *webtest.Response {
	at := strconv.FormatInt(time.Now().Unix(), 10)
	signed, _ := signature.Sign(secret, id, at, []byte(body))
	r := httptest.NewRequest(http.MethodPost, "http://spur.test/webhooks/"+system+"/mine", strings.NewReader(body))
	r.Header.Set("Webhook-Id", id)
	r.Header.Set("Webhook-Timestamp", at)
	r.Header.Set("Webhook-Signature", signed)

	return client.Do(r)
}

func sendShopify(client *laraveltest.Client, topic, body string) *webtest.Response {
	mac := hmac.New(sha256.New, []byte("shpss_0123456789abcdef"))
	mac.Write([]byte(body))
	r := httptest.NewRequest(http.MethodPost, "http://spur.test/webhooks/shopify/mine", strings.NewReader(body))
	r.Header.Set("X-Shopify-Topic", topic)
	r.Header.Set("X-Shopify-Hmac-Sha256", base64.StdEncoding.EncodeToString(mac.Sum(nil)))

	return client.Do(r)
}
