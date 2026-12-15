package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// grokReasonedCall is a real Grok reply (Grok Build 1.0.67's session title
// request, grok-4.6-build): a sealed reasoning item, a message, and a
// function call that ends before the message does.
const grokReasonedCallFile = "testdata/grok_reasoning_then_call.sse"

const grokReasonedCallID = "call-b35b8754-d11f-46c5-9c64-fed82640a7f7-0"

// grokCallUp answers a request with no tool output with the real Grok
// reply, and one with an output with a line of text, keeping each body.
type grokCallUp struct {
	mu    sync.Mutex
	sent  []map[string]any
	seen  []string // what each request was and when, for a failure (#6154)
	reply []byte
}

func (u *grokCallUp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	var q map[string]any
	json.Unmarshal(b, &q)
	u.mu.Lock()
	u.sent = append(u.sent, q)
	u.seen = append(u.seen, fmt.Sprintf("%s %s %dB tool-output=%v %s", r.Method, r.URL.Path, len(b), bytes.Contains(b, []byte(`"function_call_output"`)), time.Now().Format("15:04:05.000")))
	u.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	if !bytes.Contains(b, []byte(`"function_call_output"`)) {
		w.Write(u.reply)
		return
	}
	done := `{"id":"r2","object":"response","status":"completed","output":[{"type":"message","id":"m2","role":"assistant","status":"completed","content":[{"type":"output_text","text":"Titled.","annotations":[]}]}],"usage":{"input_tokens":5,"output_tokens":1}}`
	io.WriteString(w, sse(
		`event: response.created`+"\n"+`data: {"type":"response.created","response":{"id":"r2","object":"response","status":"in_progress","output":[]}}`,
		`event: response.output_item.added`+"\n"+`data: {"type":"response.output_item.added","output_index":0,"item":{"type":"message","id":"m2","role":"assistant","status":"in_progress","content":[]}}`,
		`event: response.output_text.delta`+"\n"+`data: {"type":"response.output_text.delta","item_id":"m2","output_index":0,"content_index":0,"delta":"Titled."}`,
		`event: response.output_item.done`+"\n"+`data: {"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"m2","role":"assistant","status":"completed","content":[{"type":"output_text","text":"Titled.","annotations":[]}]}}`,
		`event: response.completed`+"\n"+`data: {"type":"response.completed","response":`+done+`}`))
}

// askedCallID is the id of the one call a client of from was given in
// body, streamed or whole.
func askedCallID(t *testing.T, from provider.Protocol, body []byte, stream bool) string {
	t.Helper()
	var ids []string
	switch {
	case from == provider.Anthropic && stream:
		for _, ev := range sseData(t, body) {
			if cb, ok := ev["content_block"].(map[string]any); ok && cb["type"] == "tool_use" {
				ids = append(ids, cb["id"].(string))
			}
		}
	case from == provider.Anthropic:
		var m struct {
			Content []struct{ Type, ID string }
		}
		json.Unmarshal(body, &m)
		for _, c := range m.Content {
			if c.Type == "tool_use" {
				ids = append(ids, c.ID)
			}
		}
	case stream:
		for _, ev := range sseData(t, body) {
			for _, c := range ev["choices"].([]any) {
				d, _ := c.(map[string]any)["delta"].(map[string]any)
				tcs, _ := d["tool_calls"].([]any)
				for _, tc := range tcs {
					if id, _ := tc.(map[string]any)["id"].(string); id != "" {
						ids = append(ids, id)
					}
				}
			}
		}
	default:
		var m struct {
			Choices []struct {
				Message struct {
					ToolCalls []struct{ ID string } `json:"tool_calls"`
				}
			}
		}
		json.Unmarshal(body, &m)
		for _, c := range m.Choices {
			for _, tc := range c.Message.ToolCalls {
				ids = append(ids, tc.ID)
			}
		}
	}
	if len(ids) != 1 {
		t.Fatalf("%s client was given calls %v: %s", from, ids, body)
	}
	return ids[0]
}

// grokAsk is a request of from's API as Claude Desktop (Messages, thinking
// on) or a Chat client (reasoning_effort) sends one to a Grok model, with
// the call it was given answered when id isn't "".
func grokAsk(from provider.Protocol, model, id string, stream bool) string {
	s := "false"
	if stream {
		s = "true"
	}
	tool := `{"name":"session_title","description":"Generate the session_title","input_schema":{"type":"object","properties":{"session_title":{"type":"string"}},"required":["session_title"]}}`
	if from == provider.Anthropic {
		msgs := `{"role":"user","content":"Sum a.txt and b.txt into c.txt"}`
		if id != "" {
			msgs += `,{"role":"assistant","content":[{"type":"text","text":"I'll create a short, descriptive session title from that request."},{"type":"tool_use","id":"` + id + `","name":"session_title","input":{"session_title":"Sum a.txt and b.txt numbers into c.txt"}}]},` +
				`{"role":"user","content":[{"type":"tool_result","tool_use_id":"` + id + `","content":"ok"}]}`
		}
		return `{"model":"` + model + `","max_tokens":32000,"stream":` + s + `,"thinking":{"type":"adaptive"},"output_config":{"effort":"high"},"tools":[` + tool + `],"messages":[` + msgs + `]}`
	}
	msgs := `{"role":"user","content":"Sum a.txt and b.txt into c.txt"}`
	if id != "" {
		msgs += `,{"role":"assistant","content":"I'll create a short, descriptive session title from that request.","tool_calls":[{"id":"` + id + `","type":"function","function":{"name":"session_title","arguments":"{\"session_title\":\"Sum a.txt and b.txt numbers into c.txt\"}"}}]},` +
			`{"role":"tool","tool_call_id":"` + id + `","content":"ok"}`
	}
	return `{"model":"` + model + `","stream":` + s + `,"reasoning_effort":"high","tools":[{"type":"function","function":{"name":"session_title","description":"Generate the session_title","parameters":{"type":"object","properties":{"session_title":{"type":"string"}},"required":["session_title"]}}}],"messages":[` + msgs + `]}`
}

// An id whose kept reasoning magpie no longer has goes back as the call's
// own, with no reasoning; one a client cut short, or any other id, goes as
// it came.
func TestReasonedIDWithoutItsReasoning(t *testing.T) {
	fresh(t)
	id := reasonedID("call_1", []json.RawMessage{json.RawMessage(`{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"e"}`)})
	if own, items := unreasonedID(id); own != "call_1" || len(items) != 1 {
		t.Fatalf("%q: %q %v", id, own, items)
	}
	if own, items := unreasonedID(id[:len(id)-1]); own != id[:len(id)-1] || items != nil {
		t.Fatalf("cut short: %q %v", own, items)
	}
	os.RemoveAll(sigDir())
	if own, items := unreasonedID(id); own != "call_1" || items != nil {
		t.Fatalf("forgotten: %q %v", own, items)
	}
	for _, plain := range []string{"toolu_01", grokReasonedCallID, "call__rk16__"} {
		if own, items := unreasonedID(plain); own != plain || items != nil {
			t.Fatalf("%q came back %q %v", plain, own, items)
		}
	}
	r := &Request{Messages: []Message{
		{Role: "assistant", Parts: []Part{{Kind: Text, Text: "hi"}, {Kind: ToolCall, ID: id, Name: "f"}}},
		{Role: "user", Parts: []Part{{Kind: ToolResult, CallID: id, Text: "ok"}}},
	}}
	unreasonCalls(r)
	if p := r.Messages[0].Parts; len(p) != 2 || p[1].ID != "call_1" || r.Messages[1].Parts[0].CallID != "call_1" {
		t.Fatalf("forgotten reasoning: %+v", r.Messages)
	}
}
