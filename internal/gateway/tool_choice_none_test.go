package gateway

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// toolsOffNoTools is the same ask, tools off with none declared, in each
// client protocol magpie translates to Responses.
var toolsOffNoTools = []struct{ name, path, body string }{
	{"chat", "/v1/chat/completions", `{"model":"fake/m1","stream":false,"tool_choice":"none","messages":[{"role":"user","content":"hi"}]}`},
	{"anthropic", "/v1/messages", `{"model":"fake/m1","max_tokens":64,"tool_choice":{"type":"none"},"messages":[{"role":"user","content":"hi"}]}`},
	{"gemini", "/v1beta/models/fake/m1:generateContent", `{"toolConfig":{"functionCallingConfig":{"mode":"NONE"}},"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`},
}

var noneReply = sse(
	`data: {"type":"response.created","response":{"id":"resp_n","status":"in_progress","output":[]}}`,
	`data: {"type":"response.output_text.delta","output_index":0,"content_index":0,"item_id":"m1","delta":"OK"}`,
	`data: {"type":"response.completed","response":{"id":"resp_n","status":"completed","output":[]}}`)

// A vendor's Responses API is sent no tool_choice beside no tools, as
// before #3110: it has no use for one, and some turn it away.
func TestToolsOffWithoutToolsNotSentToVendor(t *testing.T) {
	for _, c := range toolsOffNoTools {
		t.Run(c.name, func(t *testing.T) {
			f := &fake{t: t, reply: noneReply}
			setup(t, provider.Responses, f)
			code, out := post(t, c.path, c.body)
			if code != 200 || strings.Contains(string(f.got), `"tool_choice"`) {
				t.Errorf("%d %s\nupstream got %s", code, out, f.got)
			}
		})
	}
}

// xAI turns away a tool_choice with no tools beside it (#378), so the
// "none" #3110 keeps is left out there even past the vendor rule above.
func TestToolsOffWithoutToolsLeftOutForXAI(t *testing.T) {
	for _, c := range toolsOffNoTools {
		t.Run(c.name, func(t *testing.T) {
			f := &fake{t: t, reply: noneReply}
			f.refuse = func(body []byte) (int, string) {
				var q map[string]any
				json.Unmarshal(body, &q)
				if tools, _ := q["tools"].([]any); len(tools) == 0 && q["tool_choice"] != nil {
					return 400, `{"code":"Client specified an invalid argument","error":"Invalid request content: A tool_choice was set on the request but no tools were specified."}`
				}
				return 0, ""
			}
			setup(t, provider.Responses, f)
			if err := provider.Save(provider.Provider{ID: "fake", Name: "Fake", Key: "k", Models: []string{"m1"}, Responses: "http://api.x.ai/v1"}); err != nil {
				t.Fatal(err)
			}
			up := httptest.NewServer(f)
			t.Cleanup(up.Close)
			s := New()
			addr := strings.TrimPrefix(up.URL, "http://")
			s.client = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, addr)
			}}}
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, httptest.NewRequest("POST", c.path, strings.NewReader(c.body)))
			if rec.Code != 200 || strings.Contains(string(f.got), `"tool_choice"`) {
				t.Errorf("%d %s\nxAI got %s", rec.Code, rec.Body.String(), f.got)
			}
		})
	}
}
