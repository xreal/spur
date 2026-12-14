package ingest

import (
	"net/netip"
	"net/url"
	"strings"

	"app/pkg/events"
)

// Touch is how a session arrived. It is stamped on every event of the
// session, so a product view three pages after a Google Ads click still
// counts for that campaign in channel_daily.
type Touch struct {
	Source, Medium, Campaign, Content, Term string
	Referrer                                string
	Acquisition                             events.Acquisition
	ClickID                                 string
	Landing                                 string
}

func (t Touch) stamp(e *events.Event) {
	e.UTMSource, e.UTMMedium, e.UTMCampaign, e.UTMContent, e.UTMTerm = t.Source, t.Medium, t.Campaign, t.Content, t.Term
	e.ReferrerDomain = t.Referrer
	e.Acquisition = t.Acquisition
	e.ClickID = t.ClickID
	e.LandingPath = t.Landing
}

func arrival(page *url.URL, referrer, siteDomain string) (Touch, bool) {
	query := page.Query()
	touch := Touch{
		Source:   strings.ToLower(utm(query, "utm_source")),
		Medium:   strings.ToLower(utm(query, "utm_medium")),
		Campaign: utm(query, "utm_campaign"),
		Content:  utm(query, "utm_content"),
		Term:     utm(query, "utm_term"),
		Referrer: referrerDomain(referrer, siteDomain, page.Hostname()),
		Landing:  events.MaskPath(events.Clip(page.EscapedPath(), events.MaxPath)),
	}

	var clickGroup events.Acquisition
	for _, click := range clickIDs {
		if query.Has(click.param) {
			touch.ClickID, clickGroup = click.param, click.group
			break
		}
	}

	if touch.Source == "" && touch.Medium == "" && touch.ClickID == "" && touch.Referrer == "" {
		return Touch{}, false
	}

	touch.Acquisition = classify(touch, clickGroup)

	return touch, true
}

func utm(query url.Values, key string) string {
	return events.Clip(strings.TrimSpace(query.Get(key)), events.MaxUTM)
}

// classify trusts what the merchant tagged first, then what the click id
// proves, then where the visitor came from.
func classify(t Touch, clickGroup events.Acquisition) events.Acquisition {
	if group, ok := mediumGroup(t.Medium, t.Source); ok {
		return group
	}
	if clickGroup != "" {
		return clickGroup
	}
	if t.Referrer != "" {
		return referrerGroup(t.Referrer)
	}
	if t.Source != "" {
		return sourceGroup(t.Source)
	}

	return events.Referral
}

// Merchants tag sources by name ("facebook") as often as by domain.
var sourceNames = map[string]events.Acquisition{
	"facebook": events.OrganicSocial, "fb": events.OrganicSocial, "instagram": events.OrganicSocial,
	"ig": events.OrganicSocial, "meta": events.OrganicSocial, "tiktok": events.OrganicSocial,
	"linkedin": events.OrganicSocial, "pinterest": events.OrganicSocial, "twitter": events.OrganicSocial,
	"x": events.OrganicSocial, "snapchat": events.OrganicSocial, "reddit": events.OrganicSocial,
	"threads": events.OrganicSocial, "youtube": events.Video,
	"chatgpt": events.AIAssistant, "openai": events.AIAssistant, "perplexity": events.AIAssistant,
	"claude": events.AIAssistant, "gemini": events.AIAssistant, "copilot": events.AIAssistant,
	"google": events.OrganicSearch, "bing": events.OrganicSearch, "duckduckgo": events.OrganicSearch,
	"ecosia": events.OrganicSearch,
}

func sourceGroup(source string) events.Acquisition {
	if group, ok := sourceNames[source]; ok {
		return group
	}

	return referrerGroup(source)
}

func mediumGroup(medium, source string) (events.Acquisition, bool) {
	switch medium {
	case "":
		return "", false
	case "cpc", "ppc", "paid", "paidsearch", "paid_search", "paid-search", "sem", "shopping", "pmax":
		// Meta and TikTok ads are tagged cpc as often as search ads are.
		if sourceGroup(source) == events.OrganicSocial {
			return events.PaidSocial, true
		}
		return events.PaidSearch, true
	case "paid_social", "paidsocial", "paid-social", "social_paid", "social-paid", "cpm_social":
		return events.PaidSocial, true
	case "social", "social-network", "social_network", "social-media", "sm", "organic_social":
		return events.OrganicSocial, true
	case "email", "e-mail", "e_mail", "mail", "newsletter":
		return events.Email, true
	case "affiliate", "affiliates", "partner", "partnership", "influencer":
		return events.Affiliate, true
	case "display", "banner", "cpm", "programmatic", "retargeting":
		return events.Display, true
	case "video", "cpv":
		return events.Video, true
	case "sms", "push", "whatsapp":
		return events.SMS, true
	case "organic":
		return events.OrganicSearch, true
	case "referral":
		return events.Referral, true
	}

	return "", false
}

type clickID struct {
	param string
	group events.Acquisition
}

// Ad platforms append these to landing URLs. Spur records which one came,
// never its value: the value is a pseudonymous identifier.
var clickIDs = []clickID{
	{"gclid", events.PaidSearch},
	{"gbraid", events.PaidSearch},
	{"wbraid", events.PaidSearch},
	{"dclid", events.Display},
	{"msclkid", events.PaidSearch},
	{"yclid", events.PaidSearch},
	{"ttclid", events.PaidSocial},
	{"li_fat_id", events.PaidSocial},
	{"twclid", events.PaidSocial},
	{"epik", events.PaidSocial},
	{"sccid", events.PaidSocial},
	{"rdt_cid", events.PaidSocial},
	{"fbclid", events.OrganicSocial}, // Meta adds it to every outbound link, paid or not
	{"igshid", events.OrganicSocial},
	{"srsltid", events.OrganicSearch}, // Google's free product listings
}

// referrerDomain keeps an external referrer's host without "www."; the
// shop's own pages, its subdomains and the page's host are internal. A host
// that is an IP address is dropped: Spur stores no IPs, whoever's they are.
func referrerDomain(referrer, siteDomain, pageHost string) string {
	if referrer == "" {
		return ""
	}

	ref, err := url.Parse(referrer)
	if err != nil || ref.Host == "" {
		return ""
	}
	if _, err := netip.ParseAddr(ref.Hostname()); err == nil {
		return ""
	}

	host := strings.TrimPrefix(strings.ToLower(ref.Hostname()), "www.")
	page := strings.TrimPrefix(strings.ToLower(pageHost), "www.")
	if host == page || (siteDomain != "" && (host == siteDomain || strings.HasSuffix(host, "."+siteDomain))) {
		return ""
	}

	return host
}

type hostGroup struct {
	group   events.Acquisition
	domains []string
}

// Order matters: AI assistants and webmail live on search and social
// engines' domains (gemini.google.com, mail.google.com).
var referrerGroups = []hostGroup{
	{events.AIAssistant, []string{
		"chatgpt.com", "chat.openai.com", "perplexity.ai", "claude.ai", "gemini.google.com",
		"bard.google.com", "copilot.microsoft.com", "meta.ai", "chat.mistral.ai", "chat.deepseek.com",
		"grok.com", "you.com", "phind.com", "poe.com", "kagi.com",
	}},
	{events.Email, []string{
		"mail.google.com", "outlook.live.com", "outlook.office.com", "outlook.office365.com",
		"mail.yahoo.com", "mail.aol.com", "navigator.gmx.net", "navigator.web.de", "email.t-online.de",
		"mail.proton.me", "icloud.com",
	}},
	{events.OrganicSearch, []string{
		"bing.com", "duckduckgo.com", "yahoo.com", "yandex.ru", "yandex.com", "baidu.com", "ecosia.org",
		"qwant.com", "startpage.com", "search.brave.com", "ask.com", "naver.com", "seznam.cz",
		"suche.t-online.de", "suche.web.de", "suche.gmx.net", "metager.org",
	}},
	{events.OrganicSocial, []string{
		"facebook.com", "fb.com", "instagram.com", "t.co", "twitter.com", "x.com", "linkedin.com",
		"lnkd.in", "pinterest.com", "pin.it", "reddit.com", "tiktok.com", "snapchat.com",
		"threads.net", "bsky.app", "mastodon.social", "xing.com", "vk.com", "t.me", "whatsapp.com",
		"discord.com", "tumblr.com", "quora.com",
	}},
	{events.Video, []string{"youtube.com", "youtu.be", "vimeo.com", "twitch.tv", "dailymotion.com"}},
}

func referrerGroup(host string) events.Acquisition {
	host = strings.TrimPrefix(strings.ToLower(host), "www.")
	for _, g := range referrerGroups {
		for _, domain := range g.domains {
			if host == domain || strings.HasSuffix(host, "."+domain) {
				return g.group
			}
		}
	}
	if isGoogle(host) {
		return events.OrganicSearch
	}
	if strings.HasPrefix(host, "pinterest.") {
		return events.OrganicSocial
	}

	return events.Referral
}

// isGoogle matches google.com, google.de, google.co.uk and their www. or
// m. variants, but not lookalikes such as google-shop.example.
func isGoogle(host string) bool {
	host = strings.TrimPrefix(host, "m.")
	rest, ok := strings.CutPrefix(host, "google.")
	if !ok {
		return false
	}

	return len(rest) >= 2 && len(rest) <= 6 && !strings.ContainsAny(rest, "-_")
}
