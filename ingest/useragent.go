package ingest

import (
	"strings"

	"app/pkg/events"
)

// UserAgent is what Spur keeps from a User-Agent header.
type UserAgent struct {
	Device         events.Device
	OS             string
	OSVersion      string
	Browser        string
	BrowserVersion string
	Bot            bool // crawlers, monitors, scripts and headless browsers
	Agent          bool // an AI assistant fetching on a person's behalf
}

const maxUserAgent = 512

// UserAgents parses User-Agent strings once and serves repeats from a
// bounded cache: a busy shop sees a few thousand distinct strings a day.
type UserAgents struct {
	cache *Cache[string, UserAgent]
}

func NewUserAgents(capacity int) *UserAgents {
	return &UserAgents{cache: NewCache[string, UserAgent](capacity)}
}

func (u *UserAgents) Parse(header string) UserAgent {
	if len(header) > maxUserAgent {
		header = header[:maxUserAgent]
	}
	if ua, ok := u.cache.Get(header); ok {
		return ua
	}

	ua := ParseUserAgent(header)
	u.cache.Put(header, ua)

	return ua
}

func ParseUserAgent(header string) UserAgent {
	s := strings.ToLower(header)
	ua := UserAgent{Bot: isBotAgent(s), Agent: isAIAgent(s)}
	if ua.Agent {
		ua.Bot = false
	}

	ua.OS, ua.OSVersion = operatingSystem(s)
	ua.Browser, ua.BrowserVersion = browser(s)
	ua.Device = device(s, ua.OS)

	return ua
}

func device(s, os string) events.Device {
	switch {
	case strings.Contains(s, "ipad"), strings.Contains(s, "tablet"), strings.Contains(s, "kindle"), strings.Contains(s, "silk/"):
		return events.Tablet
	case os == "Android" && !strings.Contains(s, "mobile"):
		return events.Tablet
	case strings.Contains(s, "mobi"), strings.Contains(s, "iphone"), strings.Contains(s, "ipod"), os == "Android":
		return events.Mobile
	case os == "Windows", os == "macOS", os == "Linux", os == "ChromeOS":
		return events.Desktop
	}

	return events.UnknownDevice
}

func operatingSystem(s string) (name, version string) {
	switch {
	case strings.Contains(s, "iphone os "), strings.Contains(s, "ipod"):
		return "iOS", versionAfter(s, "os ", '_')
	case strings.Contains(s, "ipad"):
		return "iPadOS", versionAfter(s, "cpu os ", '_')
	case strings.Contains(s, "android"):
		return "Android", versionAfter(s, "android ", '.')
	case strings.Contains(s, "windows nt "):
		return "Windows", windowsVersion(versionAfter(s, "windows nt ", ';'))
	case strings.Contains(s, "cros "):
		return "ChromeOS", ""
	case strings.Contains(s, "mac os x"):
		// Browsers froze the reported macOS version at 10.15(.7); it says
		// nothing about the real release, so none is kept.
		return "macOS", ""
	case strings.Contains(s, "linux"), strings.Contains(s, "x11"):
		return "Linux", ""
	}

	return "", ""
}

// Windows 11 still reports NT 10.0, so "10" covers both.
func windowsVersion(nt string) string {
	switch nt {
	case "10":
		return "10"
	case "6":
		return "7/8"
	}

	return ""
}

type browserToken struct {
	token, name string
	versioned   bool
}

// Order matters: in-app browsers and Chromium forks also say "chrome/" and
// "safari/", so the more specific tokens come first.
var browserTokens = []browserToken{
	{"instagram", "Instagram", false},
	{"fban/", "Facebook", false},
	{"fbav/", "Facebook", false},
	{"fb_iab", "Facebook", false},
	{"bytedancewebview", "TikTok", false},
	{"musical_ly", "TikTok", false},
	{"tiktok", "TikTok", false},
	{"pinterest", "Pinterest", false},
	{"snapchat", "Snapchat", false},
	{"linkedinapp", "LinkedIn", false},
	{"gsa/", "Google App", true},
	{"edga/", "Edge", true},
	{"edgios/", "Edge", true},
	{"edg/", "Edge", true},
	{"opr/", "Opera", true},
	{"samsungbrowser/", "Samsung Internet", true},
	{"yabrowser/", "Yandex", true},
	{"ucbrowser/", "UC Browser", true},
	{"vivaldi/", "Vivaldi", true},
	{"duckduckgo/", "DuckDuckGo", true},
	{"fxios/", "Firefox", true},
	{"firefox/", "Firefox", true},
	{"crios/", "Chrome", true},
	{"; wv)", "Android WebView", false},
	{"chrome/", "Chrome", true},
	{"chromium/", "Chromium", true},
}

func browser(s string) (name, version string) {
	for _, b := range browserTokens {
		if !strings.Contains(s, b.token) {
			continue
		}
		if !b.versioned {
			return b.name, ""
		}

		return b.name, versionAfter(s, b.token, '.')
	}

	if strings.Contains(s, "safari/") && strings.Contains(s, "version/") {
		return "Safari", versionAfter(s, "version/", '.')
	}
	if strings.Contains(s, "applewebkit") && strings.Contains(s, "mobile/") {
		return "iOS WebView", ""
	}

	return "", ""
}

// versionAfter returns the major version that follows token, such as "17"
// from "version/17.4.1".
func versionAfter(s, token string, separator byte) string {
	_, rest, ok := strings.Cut(s, token)
	if !ok {
		return ""
	}

	end := 0
	for end < len(rest) && end < 4 && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	if end == 0 || (end < len(rest) && rest[end] != separator && rest[end] != ';' && rest[end] != ' ' && rest[end] != ')' && rest[end] != '.' && rest[end] != '_') {
		return ""
	}

	return rest[:end]
}

// Tokens of automated clients that send a User-Agent of their own. Real
// browsers driven by bots are caught by spur.js's webdriver check and the
// edge bot score instead. Hosting networks are never blocked by default:
// shoppers browse through VPNs that run on them.
var botTokens = []string{
	"bot/", "bot;", "bot)", "bot-", "-bot", "_bot", "bot ", "bot.",
	"crawl", "spider", "slurp", "scraper", "headless", "phantomjs",
	"selenium", "puppeteer", "playwright", "webdriver", "lighthouse",
	"pagespeed", "gtmetrix", "pingdom", "uptime", "monitor", "statuscake",
	"facebookexternalhit", "facebookcatalog", "whatsapp/", "preview",
	"validator", "feedfetcher", "python-", "aiohttp", "httpx", "curl/",
	"wget/", "go-http-client", "java/", "okhttp", "axios/", "node-fetch",
	"undici", "libwww", "scrapy", "httpclient", "http_request", "guzzle",
	"googleother", "google-inspectiontool", "google-extended", "bytespider",
	"petalbot", "semrush", "ahrefs", "mj12", "dataforseo", "ia_archiver",
	"archive.org", "censys", "zgrab", "masscan", "nmap",
}

// Assistants that fetch a page because a person asked them to. They are
// shoppers' agents, not crawlers: Spur keeps them as surface = agent.
var aiAgentTokens = []string{
	"chatgpt-user", "claude-user", "perplexity-user", "mistralai-user",
}

// Phone makers whose model names contain "bot".
var botLookalikes = strings.NewReplacer("cubot", "cu-phone")

func isBotAgent(s string) bool {
	if s == "" || !strings.Contains(s, "/") {
		return true
	}

	s = botLookalikes.Replace(s)
	for _, token := range botTokens {
		if strings.Contains(s, token) {
			return true
		}
	}

	return false
}

func isAIAgent(s string) bool {
	for _, token := range aiAgentTokens {
		if strings.Contains(s, token) {
			return true
		}
	}

	return false
}

// BotScoreFloor is Cloudflare's line below which a request is "likely
// automated" (1 is certain, 2-29 likely).
const BotScoreFloor = 30
