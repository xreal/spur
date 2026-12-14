// Package mcp serves the API's reads to AI assistants over the Model
// Context Protocol: JSON-RPC 2.0 posted to one endpoint, answered with one
// JSON body each (the Streamable HTTP transport without streaming). The
// server keeps no session, so every request stands on its own key.
package mcp

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net/http"
	"slices"

	"go.laravel.com/web"

	"app/pkg/brand"
)

// MaxBody bounds one message, as the route's request limit; tool calls
// carry a few short arguments.
const MaxBody = 64 << 10

// protocolVersions are the revisions of MCP this server speaks, newest
// first. A client asking for another is offered the newest.
var protocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

// JSON-RPC error codes. Malformed JSON never reaches the handler: Laravel
// answers it with a 400 of its own before.
const (
	invalidRequest = -32600
	methodNotFound = -32601
	invalidParams  = -32602
)

type request struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id,omitzero"`
	Method  string         `json:"method"`
	Params  jsontext.Value `json:"params,omitzero"`
}

type response struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id"`
	Result  any            `json:"result,omitzero"`
	Error   *rpcError      `json:"error,omitzero"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Handle answers one JSON-RPC message. Notifications and the client's own
// responses need no answer, so they get a 202 without a body.
//
// The transport asks servers to check the Origin header against DNS
// rebinding. That attack borrows a browser's way into a server that trusts
// it; this one trusts nothing but the API key, which a page never holds.
func Handle(r *web.Request) *web.Response {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	var message request
	if err := json.Unmarshal(body, &message); err != nil || message.JSONRPC != "2.0" {
		return reply(message.ID, nil, &rpcError{Code: invalidRequest, Message: `The body is one JSON-RPC 2.0 message; batches are not supported.`}).
			WithStatus(http.StatusBadRequest)
	}
	if message.Method == "" || len(message.ID) == 0 {
		return web.NoContent().WithStatus(http.StatusAccepted)
	}

	result, failure := answer(r, message)

	return reply(message.ID, result, failure)
}

func answer(r *web.Request, message request) (any, *rpcError) {
	switch message.Method {
	case "initialize":
		return initialize(message.Params)
	case "ping":
		return struct{}{}, nil
	case "tools/list":
		return map[string]any{"tools": tools}, nil
	case "tools/call":
		return call(r, message.Params)
	}

	return nil, &rpcError{Code: methodNotFound, Message: "No such method: " + message.Method}
}

type initializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

func initialize(params jsontext.Value) (any, *rpcError) {
	var asked initializeParams
	if err := json.Unmarshal(params, &asked); err != nil {
		return nil, &rpcError{Code: invalidParams, Message: "initialize takes the protocolVersion the client speaks."}
	}

	version := protocolVersions[0]
	if slices.Contains(protocolVersions, asked.ProtocolVersion) {
		version = asked.ProtocolVersion
	}

	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": brand.Slug, "title": brand.Name, "version": "1.0.0"},
		"instructions": "Read-only figures of the shops this API key may see. Start with list_sites for the site IDs, " +
			"then ask a tool for one site. Periods are days in the site's own time zone (from and to, YYYY-MM-DD, " +
			"at most 90 days up to today); without them a tool reads the last 30 completed days. Money is in minor " +
			"units of the site's currency, so 12345 in EUR is 123.45 EUR.",
	}, nil
}

func reply(id jsontext.Value, result any, failure *rpcError) *web.Response {
	if len(id) == 0 {
		id = jsontext.Value("null")
	}

	return web.JSON(response{JSONRPC: "2.0", ID: id, Result: result, Error: failure})
}
