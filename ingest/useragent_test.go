package ingest

import (
	"testing"

	"app/pkg/events"
)

func TestUserAgents(t *testing.T) {
	for ua, want := range map[string]UserAgent{
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1": {
			Device: events.Mobile, OS: "iOS", OSVersion: "18", Browser: "Safari", BrowserVersion: "18"},
		"Mozilla/5.0 (iPad; CPU OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0.6778.73 Mobile/15E148 Safari/604.1": {
			Device: events.Tablet, OS: "iPadOS", OSVersion: "17", Browser: "Chrome", BrowserVersion: "131"},
		"Mozilla/5.0 (Linux; Android 14; SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/26.0 Chrome/122.0.0.0 Mobile Safari/537.36": {
			Device: events.Mobile, OS: "Android", OSVersion: "14", Browser: "Samsung Internet", BrowserVersion: "26"},
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.2903.70": {
			Device: events.Desktop, OS: "Windows", OSVersion: "10", Browser: "Edge", BrowserVersion: "131"},
		"Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0": {
			Device: events.Desktop, OS: "Linux", Browser: "Firefox", BrowserVersion: "133"},
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 Instagram 345.0.0.0.0": {
			Device: events.Mobile, OS: "iOS", OSVersion: "17", Browser: "Instagram"},
		"Mozilla/5.0 (Linux; Android 13; Pixel 7 Build/TQ3A; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/131.0.0.0 Mobile Safari/537.36 [FB_IAB/FB4A;FBAV/490.0.0.0;]": {
			Device: events.Mobile, OS: "Android", OSVersion: "13", Browser: "Facebook"},
		"Mozilla/5.0 (Linux; Android 13; CUBOT KINGKONG 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36": {
			Device: events.Mobile, OS: "Android", OSVersion: "13", Browser: "Chrome", BrowserVersion: "120"},
		"Mozilla/5.0 (compatible; GPTBot/1.2; +https://openai.com/gptbot)":                                          {Bot: true},
		"Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; ChatGPT-User/1.0; +https://openai.com/bot)": {Agent: true},
		"python-requests/2.32.3": {Bot: true},
	} {
		got := ParseUserAgent(ua)
		if got != want {
			t.Errorf("%s\n got  %+v\n want %+v", ua, got, want)
		}
	}
}
