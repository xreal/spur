package mcp

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/handlers/admin"
	"app/handlers/api"
	"app/models"
)

// Tool is how tools/list describes a tool.
type Tool struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema Schema      `json:"inputSchema"`
	Annotations Annotations `json:"annotations"`
}

// Schema is the JSON Schema of a tool's arguments.
type Schema struct {
	Type                 string              `json:"type"`
	Properties           map[string]Property `json:"properties"`
	Required             []string            `json:"required,omitempty"`
	AdditionalProperties bool                `json:"additionalProperties"`
}

type Property struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Format      string   `json:"format,omitempty"`
	Enum        []string `json:"enum,omitempty"`
}

// Annotations tell a client every tool only reads, so it may call them
// without asking the user each time.
type Annotations struct {
	ReadOnly   bool `json:"readOnlyHint"`
	OpenWorld  bool `json:"openWorldHint"`
	Idempotent bool `json:"idempotentHint"`
}

var readOnly = Annotations{ReadOnly: true, Idempotent: true}

const listSites = "list_sites"

// tools are list_sites and one tool per report of the API.
var tools = func() []Tool {
	list := []Tool{{
		Name:        listSites,
		Description: "The sites this API key may read, with the ID every other tool takes, their currency and time zone.",
		InputSchema: Schema{Type: "object", Properties: map[string]Property{}},
		Annotations: readOnly,
	}}
	for _, report := range api.Reports {
		list = append(list, toolOf(report))
	}

	return list
}()

func toolOf(report api.Report) Tool {
	properties := map[string]Property{
		"site_id": {Type: "integer", Description: "The site to read, from list_sites."},
	}
	if !report.Now {
		properties["from"] = Property{Type: "string", Format: "date", Description: "The first day of the period, in the site's time zone. Give with to."}
		properties["to"] = Property{Type: "string", Format: "date", Description: "The last day of the period, today at the latest. Give with from."}
	}
	for _, param := range report.Params {
		properties[param.Name] = Property{Type: param.Type, Description: param.Description, Enum: param.Enum}
	}

	return Tool{
		Name:        report.Tool,
		Description: report.Description,
		InputSchema: Schema{Type: "object", Properties: properties, Required: []string{"site_id"}},
		Annotations: readOnly,
	}
}

type callParams struct {
	Name      string                    `json:"name"`
	Arguments map[string]jsontext.Value `json:"arguments"`
}

// toolResult carries the figures twice, as the protocol suggests: as text
// for clients that only read text, and as structured content.
type toolResult struct {
	Content    []textContent  `json:"content"`
	Structured jsontext.Value `json:"structuredContent,omitzero"`
	IsError    bool           `json:"isError"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// call runs a tool for the key's user. An unknown tool is a protocol error;
// a site, period or argument the tool can't read is the tool's own error,
// which the assistant sees and can correct.
func call(r *web.Request, params jsontext.Value) (any, *rpcError) {
	var called callParams
	if err := json.Unmarshal(params, &called); err != nil {
		return nil, &rpcError{Code: invalidParams, Message: "tools/call takes a tool name and an object of arguments."}
	}

	user := models.CurrentUser(r).ID
	if called.Name == listSites {
		sites, err := api.ListSites(r, user)
		return result(r, map[string]any{"sites": sites}, err), nil
	}

	for _, report := range api.Reports {
		if report.Tool == called.Name {
			answer, err := run(r, report, user, called.Arguments)
			return result(r, answer, err), nil
		}
	}

	return nil, &rpcError{Code: invalidParams, Message: "No such tool: " + called.Name}
}

func run(ctx context.Context, report api.Report, user int64, arguments map[string]jsontext.Value) (api.Answer, error) {
	in := api.Input{}
	for name, value := range arguments {
		text, ok := textOf(value)
		if !ok {
			return api.Answer{}, api.Invalid(name, "The "+name+" is a string, a number, true or false.")
		}
		in[name] = text
	}

	site, err := strconv.ParseInt(in["site_id"], 10, 64)
	if err != nil {
		return api.Answer{}, api.Invalid("site_id", "The site_id is the ID of a site from list_sites.")
	}
	from, err := day(in, "from")
	if err != nil {
		return api.Answer{}, err
	}
	to, err := day(in, "to")
	if err != nil {
		return api.Answer{}, err
	}

	return report.Answer(ctx, user, site, admin.PeriodQuery{From: from, To: to}, in)
}

// textOf reads an argument as a query string would have carried it.
func textOf(value jsontext.Value) (string, bool) {
	var argument any
	if err := json.Unmarshal(value, &argument); err != nil {
		return "", false
	}

	switch argument := argument.(type) {
	case string:
		return argument, true
	case float64:
		return strconv.FormatFloat(argument, 'f', -1, 64), true
	case bool:
		return strconv.FormatBool(argument), true
	}

	return "", false
}

func day(in api.Input, name string) (*date.Date, error) {
	if in[name] == "" {
		return nil, nil
	}

	day, err := date.Parse(in[name])
	if err != nil {
		return nil, api.Invalid(name, "The "+name+" is a day such as 2026-12-01.")
	}

	return &day, nil
}

func result(r *web.Request, value any, err error) toolResult {
	if err != nil {
		return failed(r, err)
	}

	body, err := api.Marshal(value)
	if err != nil {
		return failed(r, err)
	}

	return toolResult{Content: []textContent{{Type: "text", Text: string(body)}}, Structured: body}
}

// failed tells the assistant what went wrong in words it can act on. A
// failure of the app itself is reported like any other and stays vague.
func failed(r *web.Request, err error) toolResult {
	message := err.Error()
	if web.StatusOf(err) >= http.StatusInternalServerError {
		r.Report(err)
		message = "The figures could not be read right now. Try again in a minute."
	}

	return toolResult{Content: []textContent{{Type: "text", Text: message}}, IsError: true}
}
