package feature_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/services"
	"app/tests"
)

func rpc(id int, method string, params any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}
}

func assistantOfSecondSite(t *testing.T) (*laraveltest.Client, *fakeAnalytics) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, time.December, 12, 23, 30, 0, 0, time.UTC))
	fake := &fakeAnalytics{}
	services.From(client.Context()).Analytics = fake
	_, user := memberOfSecondSite(t, client)

	return client.WithToken(apiKeyOf(t, client, user)), fake
}

func TestMCPNeedsAKey(t *testing.T) {
	client := tests.New(t)
	client.PostJSON("/mcp", rpc(1, "ping", nil)).AssertUnauthorized()
	client.WithToken("spur_unknown").PostJSON("/mcp", rpc(1, "ping", nil)).AssertUnauthorized()
}

func TestMCPInitializesAndListsReadOnlyTools(t *testing.T) {
	client, _ := assistantOfSecondSite(t)

	client.PostJSON("/mcp", rpc(1, "initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "test", "version": "1"},
	})).AssertOK().
		AssertHeader("Content-Type", "application/json").
		AssertJSONPath("id", 1).
		AssertJSONPath("result.protocolVersion", "2025-06-18").
		AssertJSONPath("result.serverInfo.name", "spur").
		AssertJSONPath("result.capabilities.tools.listChanged", false)
	client.PostJSON("/mcp", rpc(2, "initialize", map[string]any{"protocolVersion": "1999-01-01"})).AssertOK().
		AssertJSONPath("result.protocolVersion", "2025-11-25")
	notified := client.PostJSON("/mcp", map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}).AssertAccepted()
	if notified.Body != "" {
		t.Fatalf("a notification was answered with %q", notified.Body)
	}
	client.PostJSON("/mcp", rpc(3, "ping", nil)).AssertOK().AssertExactJSON(map[string]any{"jsonrpc": "2.0", "id": 3, "result": map[string]any{}})

	client.PostJSON("/mcp", rpc(4, "tools/list", nil)).AssertOK().
		AssertJSONPath("result.tools.0.name", "list_sites").
		AssertJSONMatches(func(json *webtest.JSON) {
			json.Each("result.tools", func(tool *webtest.JSON) {
				tool.Equals("annotations.readOnlyHint", true).Has("description").Has("inputSchema").Etc()
			}).Etc()
		})
	client.Get("/mcp").AssertMethodNotAllowed()
}

func TestMCPToolsReadTheSameFiguresAsTheAPI(t *testing.T) {
	client, fake := assistantOfSecondSite(t)

	client.PostJSON("/mcp", rpc(1, "tools/call", map[string]any{"name": "list_sites", "arguments": map[string]any{}})).AssertOK().
		AssertJSONPath("result.isError", false).
		AssertJSONPath("result.structuredContent.sites.0.id", 2)

	summary := client.PostJSON("/mcp", rpc(2, "tools/call", map[string]any{
		"name": "get_summary", "arguments": map[string]any{"site_id": 2, "from": "2026-12-01", "to": "2026-12-07"},
	})).AssertOK().
		AssertJSONPath("result.isError", false).
		AssertJSONPath("result.structuredContent.period", map[string]any{"from": "2026-12-01", "to": "2026-12-07"}).
		AssertJSONPath("result.structuredContent.data.current.revenue", 200).
		AssertJSONPath("result.content.0.type", "text")
	rest := client.Get("/api/v1/sites/2/summary?from=2026-12-01&to=2026-12-07").AssertOK()
	summary.AssertJSONPath("result.content.0.text", rest.Body)

	client.PostJSON("/mcp", rpc(3, "tools/call", map[string]any{
		"name": "query_metric", "arguments": map[string]any{"site_id": 2, "metric": "event_count", "event": "signup", "limit": 5},
	})).AssertOK().AssertJSONPath("result.structuredContent.data.rows.0.key", "signup")

	for _, site := range fake.sites {
		if site != 2 {
			t.Fatalf("read site %d for a key of site 2", site)
		}
	}
}

func TestMCPToolErrorsAreResultsTheAssistantCanCorrect(t *testing.T) {
	client, fake := assistantOfSecondSite(t)

	for message, args := range map[string]map[string]any{
		"No such site.": {"site_id": 1},
		"A period runs from a day to the same or a later one, ends today at the latest and spans at most 90 days.": {"site_id": 2, "from": "2026-01-01", "to": "2026-12-01"},
		"The from is a day such as 2026-12-01.":                      {"site_id": 2, "from": "yesterday", "to": "2026-12-01"},
		"The by is one of channels, referrers, campaigns, landings.": {"site_id": 2, "by": "planets"},
	} {
		client.PostJSON("/mcp", rpc(1, "tools/call", map[string]any{"name": "get_sources", "arguments": args})).AssertOK().
			AssertJSONPath("result.isError", true).
			AssertJSONPath("result.content.0.text", message)
	}
	if len(fake.sites) > 0 {
		t.Fatalf("read sites %v for arguments it refused", fake.sites)
	}
}

func TestMCPAnswersProtocolErrorsInJSONRPC(t *testing.T) {
	client, _ := assistantOfSecondSite(t)

	client.PostJSON("/mcp", rpc(1, "tools/call", map[string]any{"name": "drop_tables", "arguments": map[string]any{}})).AssertOK().
		AssertJSONPath("error.code", -32602).
		AssertJSONPath("error.message", "No such tool: drop_tables")
	client.PostJSON("/mcp", rpc(2, "resources/list", nil)).AssertOK().
		AssertJSONPath("id", 2).
		AssertJSONPath("error.code", -32601)
	client.PostJSON("/mcp", []any{rpc(3, "ping", nil)}).AssertBadRequest().
		AssertJSONPath("error.code", -32600).
		AssertJSONPath("id", nil)
	client.PostBody("/mcp", "application/json", []byte("{not json")).AssertBadRequest()
	client.PostBody("/mcp", "application/json", []byte(`{"jsonrpc":"2.0","id":4,"method":"ping","params":{"pad":"`+strings.Repeat("x", 70_000)+`"}}`)).
		AssertStatus(http.StatusRequestEntityTooLarge)
}
