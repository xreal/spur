package ingest

import (
	"net/url"
	"testing"

	"app/pkg/events"
)

func TestAcquisitionChannels(t *testing.T) {
	for _, c := range []struct {
		page, referrer string
		want           events.Acquisition
		click          string
	}{
		{"https://shop.example/?gclid=x", "https://www.google.com/", events.PaidSearch, "gclid"},
		{"https://shop.example/", "https://www.google.co.uk/", events.OrganicSearch, ""},
		{"https://shop.example/?srsltid=x", "https://www.google.de/", events.OrganicSearch, "srsltid"},
		{"https://shop.example/?fbclid=x", "https://l.facebook.com/", events.OrganicSocial, "fbclid"},
		{"https://shop.example/?utm_source=facebook&utm_medium=cpc&fbclid=x", "", events.PaidSocial, "fbclid"},
		{"https://shop.example/?ttclid=x", "", events.PaidSocial, "ttclid"},
		{"https://shop.example/?utm_source=chatgpt.com", "", events.AIAssistant, ""},
		{"https://shop.example/", "https://chatgpt.com/", events.AIAssistant, ""},
		{"https://shop.example/", "https://gemini.google.com/app", events.AIAssistant, ""},
		{"https://shop.example/", "https://mail.google.com/", events.Email, ""},
		{"https://shop.example/?utm_medium=Newsletter&utm_source=Klaviyo", "", events.Email, ""},
		{"https://shop.example/?utm_medium=affiliate&utm_source=awin", "", events.Affiliate, ""},
		{"https://shop.example/", "https://www.youtube.com/watch", events.Video, ""},
		{"https://shop.example/", "https://blog.example.org/post", events.Referral, ""},
		{"https://shop.example/", "https://google-shop.example/", events.Referral, ""},
	} {
		page, _ := url.Parse(c.page)
		touch, ok := arrival(page, c.referrer, "shop.example")
		if !ok || touch.Acquisition != c.want || touch.ClickID != c.click {
			t.Errorf("%s from %q: got %q/%q (arrived %v), want %q/%q", c.page, c.referrer, touch.Acquisition, touch.ClickID, ok, c.want, c.click)
		}
	}
}

func TestInternalNavigationIsNotAnArrival(t *testing.T) {
	for _, referrer := range []string{"", "https://shop.example/cart", "https://www.shop.example/", "https://checkout.shop.example/", "https://192.0.2.1/"} {
		page, _ := url.Parse("https://shop.example/p/1")
		if _, ok := arrival(page, referrer, "shop.example"); ok {
			t.Errorf("referrer %q started a new touch", referrer)
		}
	}
}
