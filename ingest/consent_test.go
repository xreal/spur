package ingest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"app/pkg/brand"
	"app/pkg/events"
)

const pageOn = `{"name":"page_view","url":"https://shop.example/"}`

func visitorCookie(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == brand.VisitorCookie {
			return c
		}
	}

	return nil
}

func TestTier1NeverSetsACookie(t *testing.T) {
	shop := newShop(t)
	w := shop.post("/e", `{"site":"pk_shop","events":[`+pageOn+`]}`)

	if visitorCookie(w) != nil {
		t.Fatal("a cookie was set without consent")
	}
	if e := shop.sink.last(t); e.VisitorID != 0 || e.Consent != events.Anonymous || e.SessionID == 0 {
		t.Fatalf("visitor=%d consent=%v session=%d", e.VisitorID, e.Consent, e.SessionID)
	}
}

func TestConsentIssuesAHostOnlyFirstPartyCookie(t *testing.T) {
	shop := newShop(t)
	w := shop.post("/e", `{"site":"pk_shop","consent":true,"events":[`+pageOn+`]}`)

	cookie := visitorCookie(w)
	if cookie == nil {
		t.Fatal("consent did not issue the visitor cookie")
	}
	if cookie.Domain != "" || cookie.Path != "/" || !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge != 31536000 {
		t.Fatalf("cookie attributes: %s", w.Header().Get("Set-Cookie"))
	}

	first := shop.sink.last(t)
	if first.VisitorID == 0 || first.Consent != events.Full {
		t.Fatalf("visitor=%d consent=%v", first.VisitorID, first.Consent)
	}

	// Days later, from another network: the cookie still names the visitor.
	shop.post("/e", `{"site":"pk_shop","consent":true,"events":[`+pageOn+`]}`, withCookie(cookie), from("192.0.2.9"))
	if again := shop.sink.last(t); again.VisitorID != first.VisitorID {
		t.Fatal("the same cookie gave another visitor id")
	}
}

func TestGlobalPrivacyControlOverridesConsent(t *testing.T) {
	shop := newShop(t)
	existing := &http.Cookie{Name: brand.VisitorCookie, Value: NewVisitorCookie()}
	w := shop.post("/e", `{"site":"pk_shop","consent":true,"events":[`+pageOn+`]}`, header("Sec-GPC", "1"), withCookie(existing))

	if e := shop.sink.last(t); e.VisitorID != 0 || e.Consent != events.Anonymous {
		t.Fatal("GPC must keep the visitor in Tier 1")
	}
	if c := visitorCookie(w); c == nil || c.MaxAge >= 0 {
		t.Fatal("GPC must expire an existing visitor cookie")
	}
}

func TestDenialExpiresTheCookie(t *testing.T) {
	shop := newShop(t)
	existing := &http.Cookie{Name: brand.VisitorCookie, Value: NewVisitorCookie()}
	w := shop.post("/e", `{"site":"pk_shop","consent":false,"events":[`+pageOn+`]}`, withCookie(existing))

	if c := visitorCookie(w); c == nil || c.MaxAge >= 0 {
		t.Fatal("a denial must expire the visitor cookie")
	}
	if shop.sink.last(t).VisitorID != 0 {
		t.Fatal("a denied visitor was recognized")
	}
}

func TestUndecidedConsentKeepsAnEarlierCookieButDoesNotUseIt(t *testing.T) {
	shop := newShop(t)
	existing := &http.Cookie{Name: brand.VisitorCookie, Value: NewVisitorCookie()}
	w := shop.post("/e", `{"site":"pk_shop","events":[`+pageOn+`]}`, withCookie(existing))

	if visitorCookie(w) != nil {
		t.Fatal("the cookie must stay untouched until the banner answers")
	}
	if shop.sink.last(t).VisitorID != 0 {
		t.Fatal("the cookie was used before consent was confirmed")
	}
}

func TestSiteConsentModes(t *testing.T) {
	shop := newShop(t)

	full := shop.post("/e", `{"site":"pk_full","events":[{"name":"page_view","url":"https://full.example/"}]}`)
	if visitorCookie(full) == nil || shop.sink.last(t).VisitorID == 0 {
		t.Error("a full-recognition site recognizes without a consent signal")
	}

	anon := shop.post("/e", `{"site":"pk_anon","consent":true,"events":[{"name":"page_view","url":"https://anon.example/"}]}`)
	if visitorCookie(anon) != nil || shop.sink.last(t).VisitorID != 0 {
		t.Error("a cookieless site never recognizes visitors")
	}
}

func TestARefusedBatchIssuesNoCookie(t *testing.T) {
	shop := newShop(t)
	shop.sink.full = true
	w := shop.post("/e", `{"site":"pk_shop","consent":true,"events":[`+pageOn+`]}`)

	expectStatus(t, w, http.StatusNoContent)
	if visitorCookie(w) != nil {
		t.Fatal("a cookie was issued for events that were never stored")
	}
}

func TestEveryRevocationExpiresAnExistingCookie(t *testing.T) {
	for _, c := range []struct {
		name, body string
		options    []func(*http.Request)
	}{
		{"a denial on a consent site", `{"site":"pk_shop","consent":false,"events":[` + pageOn + `]}`, nil},
		{"a denial on a full-recognition site", `{"site":"pk_full","consent":false,"events":[` + pageOn + `]}`, nil},
		{"GPC on a full-recognition site", `{"site":"pk_full","events":[` + pageOn + `]}`, []func(*http.Request){header("Sec-GPC", "1")}},
		{"consent on a cookieless site", `{"site":"pk_anon","consent":true,"events":[` + pageOn + `]}`, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			shop := newShop(t)
			existing := &http.Cookie{Name: brand.VisitorCookie, Value: NewVisitorCookie()}
			w := shop.post("/e", c.body, append(c.options, withCookie(existing))...)

			if cookie := visitorCookie(w); cookie == nil || cookie.MaxAge >= 0 {
				t.Fatal("the existing visitor cookie was not expired")
			}
			if shop.sink.last(t).VisitorID != 0 {
				t.Fatal("a revoked visitor was recognized")
			}
		})
	}
}

func TestARevocationIsAnsweredEvenWhenTheBatchIsRefused(t *testing.T) {
	shop := newShop(t)
	shop.sink.full = true
	existing := &http.Cookie{Name: brand.VisitorCookie, Value: NewVisitorCookie()}
	w := shop.post("/e", `{"site":"pk_shop","consent":false,"events":[`+pageOn+`]}`, withCookie(existing))

	if cookie := visitorCookie(w); cookie == nil || cookie.MaxAge >= 0 {
		t.Fatal("a full buffer kept a revoked cookie alive")
	}
}

func TestNoCookieIsIssuedWhenNoEventIsStored(t *testing.T) {
	shop := newShop(t)
	w := shop.post("/e", `{"site":"pk_shop","consent":true,"events":[{"name":"Add To Cart"}]}`)

	expectStatus(t, w, http.StatusNoContent)
	if visitorCookie(w) != nil {
		t.Fatal("a cookie was issued although every event was invalid")
	}
}

func TestOrbCommerceRequestsNeverTouchTheCookie(t *testing.T) {
	shop := newShop(t)
	existing := &http.Cookie{Name: brand.VisitorCookie, Value: NewVisitorCookie()}

	for _, site := range []string{"pk_full", "pk_anon"} {
		w := shop.post("/e/orb?site="+site, orbJourney, withCookie(existing))

		if visitorCookie(w) != nil {
			t.Errorf("%s: an OrbCommerce request set or expired the visitor cookie", site)
		}
		if shop.sink.last(t).VisitorID != 0 {
			t.Errorf("%s: an OrbCommerce request recognized a visitor", site)
		}
	}
}
