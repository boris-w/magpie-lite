package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
)

// magpie's web search, the one a model that can't search is given
// (webSearch: the searcher's model, a Kimi Code plan's service, the
// search APIs), is also an MCP server of its own (Kayphoon on Discord),
// so Cursor, Claude Desktop and any other agent can mount it as a
// web_search tool: Streamable HTTP at SearchMCPPath, JSON answered to each
// POST. It is a gateway route like the others: this computer calls it with
// any key, another one only while magpie is shared and with an enabled
// gateway key (lanGuard), a gateway key's limit holds each search
// (reserveFor), and a web page is turned away, as the MCP spec has a
// server check Origin.

// searchMCPVersions are the MCP versions the server speaks, newest first:
// a client asking for one of them is answered in it, any other in the first.
var searchMCPVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

type mcpMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	// a client's answer to a request of the server's (askClient)
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}

// mcpServes is whether one of magpie's own MCP servers may answer r at
// all, and r is refused when not: another machine's request without a
// gateway key, a web page's, a key held to other MCP servers.
func mcpServes(w http.ResponseWriter, r *http.Request, what, server string) bool {
	if !local(r) && !sharedWith(r) {
		http.Error(w, what+" is served to another machine only when magpie is shared on the local network and the request carries a gateway key (Authorization: Bearer <key>)", http.StatusForbidden)
		return false
	}
	// a page on this computer (localhost) gets past corsGuard; only one the
	// user listed in Settings, which corsGuard held to a gateway key, may
	// call this
	if o := r.Header.Get("Origin"); o != "" && !corsAllowed(o) {
		http.Error(w, what+" MCP server answers agents, not web pages", http.StatusForbidden)
		return false
	}
	// a gateway key held to some MCP servers (access.Key.MCP)
	return mcpKeyServe(w, r, server)
}

// serveMCP answers the JSON-RPC messages POSTed to one of magpie's own MCP
// servers (what names it in a refusal, server in the request log) with
// call, a body up to limit bytes long: guarded as a gateway route, and a
// web page turned away. Each tools/call is a row of the request log
// (callMCPTool).
func serveMCP(w http.ResponseWriter, r *http.Request, what, server string, limit int64, call func(*http.Request, mcpMessage) (any, map[string]any)) {
	if !mcpServes(w, r, what, server) {
		return
	}
	if r.Method != http.MethodPost {
		// no stream of the server's own (GET) and no session to end (DELETE)
		w.Header().Set("Allow", "POST")
		http.Error(w, "POST JSON-RPC messages here (MCP Streamable HTTP)", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readMCPBody(w, r, limit)
	if !ok {
		return
	}
	body = bytes.TrimSpace(body)
	batch := len(body) > 0 && body[0] == '['
	var msgs []mcpMessage
	var err error
	if batch {
		err = json.Unmarshal(body, &msgs)
	} else {
		var m mcpMessage
		err = json.Unmarshal(body, &m)
		msgs = []mcpMessage{m}
	}
	if err != nil || len(msgs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32700, "message": "parse error: the body isn't a JSON-RPC message"}})
		return
	}
	// one request, by a client that takes an event stream back, may be
	// answered by one, for the server to ask the client something first
	// a client that initializes is given a session id, which it sends on
	// every request after (Streamable HTTP's Mcp-Session-Id): magpie keeps
	// nothing by it and never refuses a request for it, but tells two
	// clients of one server apart by it, as Magpie Browser does to give
	// each its own tab (browserSession, hubSession)
	if r.Header.Get("Mcp-Session-Id") == "" && slices.ContainsFunc(msgs, func(m mcpMessage) bool { return m.Method == "initialize" }) {
		w.Header().Set("Mcp-Session-Id", newMCPSession())
	}
	x := &mcpExchange{w: w, canStream: !batch && strings.Contains(r.Header.Get("Accept"), "text/event-stream")}
	r = r.WithContext(context.WithValue(r.Context(), mcpExchangeKey{}, x))
	var out []any
	for _, m := range msgs {
		// a notification (no id) or a response to the server is answered
		// with nothing; a response is handed to the request it answers
		if m.Method == "" && len(m.ID) > 0 {
			clientAnswered(m)
		}
		if len(m.ID) == 0 || bytes.Equal(m.ID, []byte("null")) || m.Method == "" {
			continue
		}
		var result any
		var rpcErr map[string]any
		switch {
		case m.Method == "tools/call":
			if rpcErr = mcpKeyCall(r, server, m); rpcErr == nil {
				result, rpcErr = callMCPTool(r, server, m, call)
			}
		case m.Method == "tools/list":
			if result, rpcErr = call(r, m); rpcErr == nil {
				result = mcpKeyList(r, server, result)
			}
		default:
			result, rpcErr = call(r, m)
		}
		reply := map[string]any{"jsonrpc": "2.0", "id": m.ID}
		if rpcErr != nil {
			reply["error"] = rpcErr
		} else {
			reply["result"] = result
		}
		out = append(out, reply)
	}
	if x.streamed {
		x.send(out[0])
		return
	}
	if len(out) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if batch {
		writeJSON(w, http.StatusOK, out)
		return
	}
	writeJSON(w, http.StatusOK, out[0])
}

// mcpVersion is the MCP version an initialize is answered in: the one it
// asks for when the server speaks it, else the newest.
func mcpVersion(m mcpMessage) string {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	json.Unmarshal(m.Params, &p)
	if slices.Contains(searchMCPVersions, p.ProtocolVersion) {
		return p.ProtocolVersion
	}
	return searchMCPVersions[0]
}

func toolResult(text string, isError bool) map[string]any {
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": isError}
}

type searchMCPError string

func (e searchMCPError) Error() string { return string(e) }

// readMCPBody reads a request body of at most limit bytes, answering 413
// for a longer one. A LimitReader alone ends at the limit as if the body
// had, so a valid message padded past it was read as its prefix and run
// (#1766); one byte more tells a body that ended from one that was cut.
func readMCPBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	if r.Body == nil {
		return nil, true
	}
	tooLarge := func() ([]byte, bool) {
		w.Header().Set("Connection", "close")
		http.Error(w, "the request body is longer than this server takes", http.StatusRequestEntityTooLarge)
		return nil, false
	}
	if r.ContentLength > limit {
		return tooLarge()
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil, false
	}
	if int64(len(body)) > limit {
		return tooLarge()
	}
	return body, true
}
