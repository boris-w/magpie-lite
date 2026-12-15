package gateway

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// vertexSSE is a streamGenerateContent reply as Vertex AI sends it: each
// chunk on a data line, the blank line after it, in CRLF.
func vertexSSE(chunks ...string) string {
	var b strings.Builder
	for _, c := range chunks {
		b.WriteString("data: " + c + "\r\n\r\n")
	}
	return b.String()
}

// vertexCallSig is the thought signature gemini-3.8-flash gave the first
// of vertexCalls' two calls.
const vertexCallSig = "AY89a19eCdKurFEZ2PceOgYiyMwbMm8TLwl8DZzdn3Ie0nS/ZbkvknSZpfyQAGrkATnFm+UEFu0E3u1mq2ibcTRDR+OeTI1lJHgtGpX6GDlhcIixdZ20"

// vertexCalls is gemini-3.8-flash's reply on Vertex AI (2026-10-06) to
// "Weather in Paris and in Tokyo? Call the tool for both cities at once.":
// two calls made at once, the first one signed and the second not.
var vertexCalls = vertexSSE(
	`{"candidates": [{"content": {"role": "model","parts": [{"functionCall": {"name": "get_weather","args": {"city": "Paris"},"id": "call_463646"},"thoughtSignature": "`+vertexCallSig+`"}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:17.651275Z","responseId": "pUrFaovgJ-iV4_UP_reImQI"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"functionCall": {"name": "get_weather","args": {"city": "Tokyo"},"id": "call_463649"}}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:17.651275Z","responseId": "pUrFaovgJ-iV4_UP_reImQI"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"text": ""}]},"finishReason": "STOP"}],"usageMetadata": {"promptTokenCount": 38,"candidatesTokenCount": 32,"totalTokenCount": 70,"trafficType": "ON_DEMAND","promptTokensDetails": [{"modality": "TEXT","tokenCount": 38}],"candidatesTokensDetails": [{"modality": "TEXT","tokenCount": 32}]},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:17.651275Z","responseId": "pUrFaovgJ-iV4_UP_reImQI"}`,
)

// vertexThought is its reply to "Is 391 prime? Answer in one short
// sentence." at medium, with thoughts asked for: the summary of its
// thinking a part of its own, then the answer, then a signature on an
// empty part (cut short here).
var vertexThought = vertexSSE(
	`{"candidates": [{"content": {"role": "model","parts": [{"text": "**Testing Divisibility**\n\nI'm currently evaluating the primality of 391. My process involves checking for divisibility by prime numbers up to its square root, which is approximately 19.77. I've begun testing with primes 2, 3, 5, 7, 11, 13, 17, and 19.\n\n","thought": true}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:34.699816Z","responseId": "tkrFaqjbKvuW4_UPjdTc0QI"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"text": "No, 391 is not prime because it is"}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:34.699816Z","responseId": "tkrFaqjbKvuW4_UPjdTc0QI"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"text": " divisible by 17 and 23 ($17 \\times 23 = 391$)."}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:34.699816Z","responseId": "tkrFaqjbKvuW4_UPjdTc0QI"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"text": "","thoughtSignature": "AY89a18F86qTRNOglIpYqN/kZnCtY22JzpO9qF7Q27EsQ3bPInT9r2XEy8I6A9+V"}]},"finishReason": "STOP"}],"usageMetadata": {"promptTokenCount": 13,"candidatesTokenCount": 35,"totalTokenCount": 518,"trafficType": "ON_DEMAND","promptTokensDetails": [{"modality": "TEXT","tokenCount": 13}],"candidatesTokensDetails": [{"modality": "TEXT","tokenCount": 35}],"thoughtsTokenCount": 470},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:23:34.699816Z","responseId": "tkrFaqjbKvuW4_UPjdTc0QI"}`,
)

// vertexPong is its reply to "Reply with exactly: pong".
var vertexPong = vertexSSE(
	`{"candidates": [{"content": {"role": "model","parts": [{"text": "pong"}]}}],"usageMetadata": {"trafficType": "ON_DEMAND"},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:24:49.613681Z","responseId": "AUvFarG6Ja6Z4_UP_LrtmQ8"}`,
	`{"candidates": [{"content": {"role": "model","parts": [{"text": "","thoughtSignature": "AY89a19YHSyyko7R+JBFg2gQERtPZVqEh2b7wGoISK4KuSyD7e/9GTg2CbOhNOI+"}]},"finishReason": "STOP"}],"usageMetadata": {"promptTokenCount": 5,"candidatesTokenCount": 1,"totalTokenCount": 6,"trafficType": "ON_DEMAND","promptTokensDetails": [{"modality": "TEXT","tokenCount": 5}],"candidatesTokensDetails": [{"modality": "TEXT","tokenCount": 1}]},"modelVersion": "gemini-3.8-flash","createTime": "2026-10-06T19:24:49.613681Z","responseId": "AUvFarG6Ja6Z4_UP_LrtmQ8"}`,
)

// What Vertex AI's streamGenerateContent answered requests it turned away
// with (2026-10-06), as JSON, under a Content-Type of text/event-stream.
const (
	vertexMinimalFlash = "{\n  \"error\": {\n    \"code\": 400,\n    \"message\": \"Thinking level is unsupported: THINKING_LEVEL_MINIMAL\",\n    \"status\": \"INVALID_ARGUMENT\"\n  }\n}\n"
	vertexMinimalPro   = "{\n  \"error\": {\n    \"code\": 400,\n    \"message\": \"Unable to submit request because thinking_level MINIMAL is not supported by this model. Learn more: https://cloud.google.com/vertex-ai/generative-ai/docs/model-reference/gemini\",\n    \"status\": \"INVALID_ARGUMENT\"\n  }\n}\n"
	vertexBadSig       = "{\n  \"error\": {\n    \"code\": 400,\n    \"message\": \"Invalid thought signature.\",\n    \"status\": \"INVALID_ARGUMENT\"\n  }\n}\n"
	vertexMissingSig   = "{\n  \"error\": {\n    \"code\": 400,\n    \"message\": \"Function call is missing a thought_signature in functionCall parts. This is required for tools to work correctly, and missing thought_signature may lead to degraded model performance. Additional data, function call `default_api:get_weather` , position 2. Please refer to https://ai.google.dev/gemini-api/docs/thought-signatures for more details.\",\n    \"status\": \"INVALID_ARGUMENT\"\n  }\n}\n"
)

// What Vertex AI takes that no other upstream does stays Vertex AI's:
// Factory's generateContent is still sent the model in its body and goes to
// its own path. Thought signatures are every Gemini path's (#1445), so
// Vertex AI's calls go back as it signed them and reach the client in
// their ids.
func TestVertexOnlyForVertex(t *testing.T) {
	r := &Request{Messages: []Message{
		{Role: "user", Parts: []Part{{Kind: Text, Text: "hi"}}},
		{Role: "assistant", Parts: []Part{
			{Kind: ToolCall, ID: "call_1", Name: "bash", Args: json.RawMessage(`{}`), Signature: vertexCallSig},
			{Kind: ToolCall, ID: "call_2", Name: "bash", Args: json.RawMessage(`{}`)}}},
		{Role: "user", Parts: []Part{{Kind: ToolResult, CallID: "call_1", Text: "a"}, {Kind: ToolResult, CallID: "call_2", Text: "b"}}},
	}, Effort: "xhigh", Thinking: true}
	calls := func(b []byte) []any {
		var m map[string]any
		json.Unmarshal(b, &m)
		return m["contents"].([]any)[1].(map[string]any)["parts"].([]any)
	}

	vertex := provider.Provider{ID: "google-vertex", Preset: provider.VertexPreset}
	b, _ := buildFor(vertex, provider.Gemini, r, "gemini-3.1-pro-preview")
	var top map[string]any
	json.Unmarshal(b, &top)
	if _, ok := top["model"]; ok {
		t.Errorf("Vertex AI's body has a model: %s", b)
	}
	got := calls(b)
	if got[0].(map[string]any)["thoughtSignature"] != vertexCallSig || got[1].(map[string]any)["thoughtSignature"] != nil {
		t.Errorf("Vertex AI was sent %v", got)
	}

	ids := func(dec func(string, func(Event)) error) []string {
		var out []string
		for _, line := range strings.Split(vertexCalls, "\r\n\r\n") {
			if data, ok := strings.CutPrefix(line, "data: "); ok {
				dec(data, func(e Event) {
					if e.Kind == KToolStart {
						out = append(out, e.ID)
					}
				})
			}
		}
		return out
	}
	if got := ids(decoder(provider.Gemini)); !slices.Equal(got, []string{signedID("call_463646", vertexCallSig), "call_463649"}) {
		t.Errorf("Vertex AI's calls came out as %v", got)
	}
}

// A Gemini before 2.5 is sent no thinkingConfig, as it doesn't think, and
// a 2.5 is held to its own budget range whatever effort it is asked for.
func TestVertexThinkingRange(t *testing.T) {
	for _, c := range []struct {
		name, model string
		r           Request
		want        map[string]any
	}{
		{"2.0 high", "gemini-2.0-flash-001", Request{Effort: "high", Thinking: true}, nil},
		{"2.0 off", "gemini-2.0-flash-001", Request{Effort: "none", ThinkOff: true}, nil},
		{"1.5 thinking", "gemini-1.5-pro-002", Request{Thinking: true}, nil},
		{"2.5 flash xhigh", "gemini-2.5-flash", Request{Effort: "xhigh"}, map[string]any{"includeThoughts": true, "thinkingBudget": 24576}},
		{"2.5 flash-lite max", "gemini-2.5-flash-lite-preview", Request{Effort: "max"}, map[string]any{"includeThoughts": true, "thinkingBudget": 24576}},
		{"2.5 pro max", "gemini-2.5-pro", Request{Effort: "max"}, map[string]any{"includeThoughts": true, "thinkingBudget": 32000}},
	} {
		if got := vertexThinking(&c.r, c.model); !maps.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// Vertex AI's retries are its own. Another upstream that answers a request
// with reasoning off with Vertex AI's words for minimal turned away is
// asked once, its 400 the client's, and is asked with reasoning off again
// next time.
func TestVertexMinimalRetryOnlyForVertex(t *testing.T) {
	var sent []any
	f := &fake{t: t, reply: sse(`data: [DONE]`)}
	f.refuse = func(b []byte) (int, string) {
		var v map[string]any
		json.Unmarshal(b, &v)
		sent = append(sent, v["reasoning_effort"])
		return 400, vertexMinimalPro
	}
	up := setup(t, provider.Chat, f)
	if err := catalog.SaveLive("fake", up.URL+"/v1", []catalog.Model{{ID: "m1", Context: 128000, Efforts: []string{"none", "low", "high"}}}); err != nil {
		t.Fatal(err)
	}
	srv := New()
	for turn := range 2 {
		sent = nil
		if code, body := postTo(t, srv, "/v1/messages", autoModeAsk("m1")); code != 400 {
			t.Fatalf("turn %d: %d %s", turn+1, code, body)
		}
		if !slices.Equal(sent, []any{"none"}) {
			t.Errorf("turn %d: efforts sent %v, want none once", turn+1, sent)
		}
	}
}

// Nor is another upstream that answers a signed call with "Invalid thought
// signature." asked again without the signatures: once, its 400 the
// client's.
func TestVertexRetriesOnlyForVertex(t *testing.T) {
	fresh(t)
	var mu sync.Mutex
	asked := 0
	refusal := ""
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked++
		out := refusal
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, out)
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Chat: up.URL + "/v1", Key: "key", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	s := New()
	for _, c := range []struct{ name, refusal, path, body string }{
		{"signature", vertexBadSig, "/v1/messages", `{"model":"relay/m1","max_tokens":100,"messages":[
			{"role":"user","content":"weather?"},
			{"role":"assistant","content":[{"type":"tool_use","id":"` + signedID("call_1", vertexCallSig) + `","name":"get_weather","input":{}}]},
			{"role":"user","content":[{"type":"tool_result","tool_use_id":"` + signedID("call_1", vertexCallSig) + `","content":"sunny"}]}],
			"tools":[{"name":"get_weather","input_schema":{"type":"object"}}]}`},
	} {
		mu.Lock()
		asked, refusal = 0, c.refusal
		mu.Unlock()
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest("POST", c.path, strings.NewReader(c.body)))
		mu.Lock()
		n := asked
		mu.Unlock()
		if rec.Code != http.StatusBadRequest || n != 1 {
			t.Errorf("%s: status %d after %d requests, want the 400 after one: %s", c.name, rec.Code, n, rec.Body.String())
		}
	}
}
