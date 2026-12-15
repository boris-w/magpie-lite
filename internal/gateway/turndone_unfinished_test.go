package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// emo172 (#4866): a reply that ended unfinished under a 200 is no task
// done. Its error event, a Responses reply failed or incomplete, one cut
// at its length are seen in every wire format, split anywhere; a success
// that only names an error ("error":null, a mention in text) is not. A
// tool search Codex runs itself is a tool call.
func TestReplyScanUnfinished(t *testing.T) {
	for _, c := range []struct {
		name, body  string
		cut, called bool
	}{
		// the ChatGPT backend's, as Codex got them (a tool's item is no
		// reply's end, every other line is)
		{"responses failed", `data: {"type":"response.failed","sequence_number":1,"response":{"id":"r0","status":"failed","error":{"code":"usage_limit_reached","message":"You've hit your usage limit. Upgrade to Pro, or try again in 2 hours."}}}`, true, false},
		{"responses incomplete", `data: {"type":"response.incomplete","response":{"id":"resp_cut","object":"response","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"reasoning","id":"rs_1","summary":[]}]}}`, true, false},
		{"responses error event", `data: {"type": "error","code":"server_error","message":"An error occurred while processing your request."}`, true, false},
		{"responses completed", `data: {"type":"response.completed","response":{"id":"r1","status":"completed","error":null,"incomplete_details":null,"output":[{"type":"message","content":[{"type":"output_text","text":"the \"type\":\"error\" case is fixed"}]}]}}`, false, false},
		{"responses tool search", `data: {"type":"response.output_item.done","item":{"type":"tool_search_call","execution":"client","call_id":"ts_1","status":"completed","arguments":{"query":"calendar"}}}`, false, true},
		// Anthropic's
		{"anthropic error", "event: error\n" + `data: {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`, true, false},
		{"anthropic max_tokens", `data: {"type":"message_delta","delta":{"stop_reason":"max_tokens","stop_sequence":null},"usage":{"output_tokens":32000}}`, true, false},
		{"anthropic end_turn", `data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":12}}`, false, false},
		// Chat's
		{"chat error", `data: {"error":{"message":"upstream overloaded","type":"api_error"}}`, true, false},
		{"chat length", `data: {"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"length"}]}`, true, false},
		{"chat stop", `data: {"id":"c1","choices":[{"index":0,"delta":{"content":"set \"error\":{} and \"finish_reason\":\"length\""},"finish_reason":"stop"}]}`, false, false},
		// Gemini's
		{"gemini max tokens", `data: {"candidates":[{"content":{"parts":[{"text":"so"}],"role":"model"},"finishReason": "MAX_TOKENS"}]}`, true, false},
		{"gemini error", `data: {"error":{"code":502,"message":"no reply","status":"UNAVAILABLE"}}`, true, false},
		{"gemini stop", `data: {"candidates":[{"content":{"parts":[{"text":"so"}],"role":"model"},"finishReason":"STOP"}]}`, false, false},
	} {
		for _, at := range []int{0, 1, 9, 17, len(c.body) / 2, len(c.body) - 3} {
			var s toolScan
			at = min(max(at, 0), len(c.body))
			s.add([]byte(c.body[:at]))
			s.add([]byte(c.body[at:]))
			if s.cut != c.cut || s.called() != c.called || s.ended == c.called {
				t.Errorf("%s split at %d: cut %v called %v ended %v", c.name, at, s.cut, s.called(), s.ended)
			}
		}
	}
	// the agent gone before the reply's end is unfinished; gone after it,
	// as Codex hangs up once it has response.completed, is not
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	mid := &toolScan{ctx: ctx}
	mid.add([]byte(`data: {"type":"response.output_text.delta","delta":"wor"}`))
	if !mid.unfinished() {
		t.Error("gone mid-reply: finished")
	}
	whole := &toolScan{ctx: ctx}
	whole.add([]byte(`data: {"type":"response.completed","response":{"id":"r1","status":"completed"}}`))
	if whole.unfinished() {
		t.Error("gone after the reply's end: unfinished")
	}
	var none *toolScan
	none.add([]byte(`"type":"error"`))
	if none.unfinished() {
		t.Fatal("a nil scan unfinished")
	}
}

// emo172 (#4866), the routed siblings: a reply relayed to the agent in its
// own protocol (Chat, Responses, Anthropic) that ends with an error event,
// failed or incomplete, or cut at its length, all under the upstream's
// 200, is no task done; the next whole reply ends the turn.
func TestTurnDoneRoutedUnfinished(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	noRests()
	t.Cleanup(noRests)
	var reply atomic.Value // the next reply's events, "" for a whole one
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		if ev, _ := reply.Load().(string); ev != "" {
			io.WriteString(w, ev)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			io.WriteString(w, sse(`data: {"id":"c1","choices":[{"index":0,"delta":{"role":"assistant","content":"done"}}]}`,
				`data: {"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`, `data: [DONE]`))
		case strings.HasSuffix(r.URL.Path, "/responses"):
			io.WriteString(w, sse(`data: {"type":"response.created","response":{"id":"r1","status":"in_progress"}}`,
				`data: {"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"m1","role":"assistant","content":[{"type":"output_text","text":"done"}]}}`,
				`data: {"type":"response.completed","response":{"id":"r1","status":"completed","usage":{"input_tokens":9,"output_tokens":2}}}`))
		default:
			io.WriteString(w, sse("event: message_start\n"+`data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m1","content":[],"stop_reason":null,"usage":{"input_tokens":9,"output_tokens":1}}}`,
				"event: content_block_start\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
				"event: content_block_delta\n"+`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"done"}}`,
				"event: content_block_stop\n"+`data: {"type":"content_block_stop","index":0}`,
				"event: message_delta\n"+`data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":2}}`,
				"event: message_stop\n"+`data: {"type":"message_stop"}`))
		}
	}))
	defer srv.Close()
	if err := provider.Save(provider.Provider{ID: "plan", Name: "Plan", Chat: srv.URL + "/v1", Responses: srv.URL + "/v1", Anthropic: srv.URL, Models: []string{"m1"}, Key: "k"}); err != nil {
		t.Fatal(err)
	}
	s := New()
	send := func(path, body, session, events string) {
		reply.Store(events)
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set(SessionHeader, session)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
	}
	chat := `{"model":"plan/m1","stream":true,"messages":[{"role":"user","content":"hi"}]}`
	responses := `{"model":"plan/m1","stream":true,"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`
	messages := `{"model":"plan/m1","stream":true,"max_tokens":100,"messages":[{"role":"user","content":"hi"}]}`
	chatText := `data: {"id":"c1","choices":[{"index":0,"delta":{"role":"assistant","content":"wor"}}]}`
	respText := `data: {"type":"response.created","response":{"id":"r1","status":"in_progress"}}` + "\n\n" +
		`data: {"type":"response.output_text.delta","output_index":0,"content_index":0,"item_id":"m1","delta":"wor"}`
	anthText := "event: message_start\n" + `data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m1","content":[],"stop_reason":null,"usage":{"input_tokens":9,"output_tokens":1}}}` + "\n\n" +
		"event: content_block_start\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}` + "\n\n" +
		"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"wor"}}`
	for _, c := range []struct{ name, path, body, events string }{
		{"chat error event", "/v1/chat/completions", chat, sse(chatText, `data: {"error":{"message":"upstream overloaded","type":"api_error"}}`)},
		{"chat length", "/v1/chat/completions", chat, sse(chatText, `data: {"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"length"}]}`, `data: [DONE]`)},
		{"responses failed", "/v1/responses", responses, sse(respText, `data: {"type":"response.failed","response":{"id":"r1","status":"failed","error":{"code":"server_error","message":"upstream fell over"}}}`)},
		{"responses incomplete", "/v1/responses", responses, sse(respText, `data: {"type":"response.incomplete","response":{"id":"r1","status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[]}}`)},
		{"anthropic error event", "/v1/messages", messages, sse(anthText, "event: error\n"+`data: {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`)},
		{"anthropic max_tokens", "/v1/messages", messages, sse(anthText, "event: content_block_stop\n"+`data: {"type":"content_block_stop","index":0}`,
			"event: message_delta\n"+`data: {"type":"message_delta","delta":{"stop_reason":"max_tokens","stop_sequence":null},"usage":{"output_tokens":100}}`,
			"event: message_stop\n"+`data: {"type":"message_stop"}`)},
	} {
		t.Run(c.name, func(t *testing.T) {
			ends, _ := turnsFollowed(t, time.Nanosecond)
			session := "s-" + strings.ReplaceAll(c.name, " ", "-")
			send(c.path, c.body, session, c.events)
			noEnd(t, ends, c.name)
			send(c.path, c.body, session, "")
			if e := gotEnd(t, ends); e.Session != session {
				t.Fatalf("end %+v", e)
			}
		})
	}
}
