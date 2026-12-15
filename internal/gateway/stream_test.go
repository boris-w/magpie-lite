package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/boris-w/magpie-lite/internal/config"
)

func TestInterleavedToolCalls(t *testing.T) {
	scripts := map[config.Protocol]string{
		config.Chat: sse(
			`data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"one","function":{"name":"first","arguments":"{\"x\":"}},{"index":1,"id":"two","function":{"name":"second","arguments":"{\"y\":"}}]}}]}`,
			`data: {"choices":[{"index":"0","delta":{"tool_calls":[{"index":1,"id":"two","function":{"arguments":"2}"}},{"index":0,"id":"one","function":{"arguments":"1}"}}]}}]}`,
			`data: {"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
			`data: [DONE]`),
		config.Responses: sse(
			`data: {"type":"response.created","response":{"id":"resp_abc"}}`,
			`data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"a","name":"first","call_id":"one"}}`,
			`data: {"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","id":"b","name":"second","call_id":"two"}}`,
			`data: {"type":"response.function_call_arguments.delta","item_id":"a","delta":"{\"x\":"}`,
			`data: {"type":"response.function_call_arguments.delta","item_id":"b","delta":"{\"y\":"}`,
			`data: {"type":"response.function_call_arguments.delta","output_index":1,"delta":"2}"}`,
			`data: {"type":"response.output_item.done","output_index":1,"item":{"type":"function_call","id":"b","call_id":"two","arguments":"{\"y\":2}"}}`,
			`data: {"type":"response.function_call_arguments.done","item_id":"a","arguments":"{\"x\":1}"}`,
			`data: {"type":"response.completed","response":{"status":"completed","output":[{"id":"a","type":"function_call","call_id":"one"},{"id":"b","type":"function_call","call_id":"two"}]}}`),
	}
	for proto, script := range scripts {
		t.Run(string(proto), func(t *testing.T) {
			handler := setup(t, proto, &fake{reply: script})
			code, body := post(t, handler, "/v1/messages", `{"model":"m1","messages":[{"role":"user","content":"use tools"}]}`)
			var got struct {
				Content []aBlock `json:"content"`
				Stop    string   `json:"stop_reason"`
			}
			if code != 200 || json.Unmarshal([]byte(body), &got) != nil || len(got.Content) != 2 || got.Stop != "tool_use" {
				t.Fatalf("%d %s", code, body)
			}
			a, b := got.Content[0], got.Content[1]
			if a.Name != "first" || b.Name != "second" || a.ID != "one" || b.ID != "two" || string(a.Input) != `{"x":1}` || string(b.Input) != `{"y":2}` {
				t.Errorf("tool calls crossed: %s", body)
			}
		})
	}
}

func TestResponsesStreamCallIDs(t *testing.T) {
	w := httptest.NewRecorder()
	enc := encoder(config.Responses, newSSEWriter(w), "daily")
	enc.event(Event{Kind: KStart})
	for _, id := range []string{"one", "two"} {
		enc.event(Event{Kind: KToolStart, Name: id, ID: id})
		enc.event(Event{Kind: KToolArgs, Text: "{}"})
	}
	enc.event(Event{Kind: KStop, Stop: "tool"})
	enc.finish()
	var ids []string
	for _, e := range events(w.Body.String()) {
		if e["type"] == "response.output_item.done" {
			ids = append(ids, e["item"].(map[string]any)["call_id"].(string))
		}
	}
	if strings.Join(ids, ",") != "one,two" {
		t.Fatalf("got %v", ids)
	}
}

func TestFinalResponseOnly(t *testing.T) {
	handler := setup(t, config.Responses, &fake{reply: sse(`data: {"type":"response.completed","response":{"output":[{"type":"message","content":[{"type":"output_text","text":"all at once"}]}]}}`)})
	code, body := post(t, handler, "/v1/chat/completions", `{"model":"m1","messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 || !strings.Contains(body, "all at once") {
		t.Errorf("lost final output: %d %s", code, body)
	}
}

func TestGeminiSnakeCase(t *testing.T) {
	r, err := parseGemini([]byte(`{"contents":[{"role":"user","parts":[{"inline_data":{"mime_type":"image/jpeg","data":"abcd"}}]},{"role":"model","parts":[{"function_call":{"name":"check","args":{"some_key":"value"}}}]}]}`))
	if err != nil || len(r.Messages) != 2 || r.Messages[0].Parts[0].MediaType != "image/jpeg" || string(r.Messages[1].Parts[0].Args) != `{"some_key":"value"}` {
		t.Fatalf("bad request after normalization: %+v %v", r, err)
	}
}

func TestUsageRing(t *testing.T) {
	s := testServer(t, nil)
	for i := range 150 {
		s.record(Call{Status: http.StatusOK, Attempts: i}, Usage{Input: 2, CacheRead: 1, Output: 4})
	}
	stats := s.Stats()
	if stats.Requests != 150 || stats.Failed != 0 || stats.Input != 450 || stats.Output != 600 || len(stats.Recent) != 100 || stats.Recent[0].Attempts != 149 || stats.Recent[99].Attempts != 50 {
		t.Fatal("bad aggregate or history order")
	}
	stats.Recent[0].Status = 400
	if s.Stats().Recent[0].Status != http.StatusOK {
		t.Fatal("snapshot shared history storage")
	}
}
