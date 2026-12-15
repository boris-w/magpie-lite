package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// extractFinalAnthropicUsage reads the final Anthropic usage object from
// either a whole JSON reply or an SSE stream's message_delta event, along
// with message_start's usage when streamed.
func extractFinalAnthropicUsage(t *testing.T, stream bool, raw string) (startUsageMap, finalUsageMap map[string]any) {
	t.Helper()
	if !stream {
		var msg struct {
			Usage map[string]any `json:"usage"`
		}
		if err := json.Unmarshal([]byte(raw), &msg); err != nil {
			t.Fatalf("unmarshal whole message: %v\nraw: %s", err, raw)
		}
		return nil, msg.Usage
	}
	for _, line := range strings.Split(raw, "\n") {
		data, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "data: ")
		if !ok {
			continue
		}
		var ev struct {
			Type    string `json:"type"`
			Message struct {
				Usage map[string]any `json:"usage"`
			} `json:"message"`
			Usage map[string]any `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "message_start":
			startUsageMap = ev.Message.Usage
		case "message_delta":
			finalUsageMap = ev.Usage
		}
	}
	if finalUsageMap == nil {
		t.Fatalf("missing message_delta usage in stream:\n%s", raw)
	}
	return startUsageMap, finalUsageMap
}

// An Anthropic passthrough upstream (e.g. DeepSeek's Anthropic API) that
// already sends its own server_tool_use blocks and usage is forwarded byte
// for byte and logged once (#9584).
func TestDeepSeekPassthroughSearchUsageUnchanged(t *testing.T) {
	fresh(t)
	const searchlessReply = `{"id":"m0","type":"message","role":"assistant","model":"deepseek-flash","content":[{"type":"text","text":"Plain reply."}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":5}}`
	mode := "search"
	wantStream := strings.Replace(deepSeekNativeStream,
		`{"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"Found it."}}`,
		`{"delta":{"text":"Found it.","type":"text_delta"},"index":2,"type":"content_block_delta"}`, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			io.WriteString(w, `{"data":[{"id":"deepseek-flash"}]}`)
			return
		}
		var q struct {
			Stream bool `json:"stream"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &q)
		if mode == "plain" {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, searchlessReply)
			return
		}
		if q.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, wantStream)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, deepSeekNative)
	}))
	t.Cleanup(srv.Close)
	searchesOn(t, provider.Anthropic, srv.URL)
	save(t, provider.Provider{ID: "ds", Name: "DeepSeek", Key: "k", Anthropic: srv.URL + "/anthropic", Models: []string{"deepseek-flash"}})

	h := New().Handler()
	post := func(body string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("http %d: %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	const msgs = `"messages":[{"role":"user","content":"search kangaroo orbit 7781"}],"tools":[{"type":"web_search_20250305","name":"web_search"}]`
	before, _ := searchRows(t)
	if got := post(`{"model":"deepseek-flash","max_tokens":100,` + msgs + `}`); got != deepSeekNative {
		t.Fatalf("whole passthrough modified:\ngot:  %s\nwant: %s", got, deepSeekNative)
	}
	if got := post(`{"model":"deepseek-flash","max_tokens":100,"stream":true,` + msgs + `}`); got != wantStream {
		t.Fatalf("stream passthrough modified:\ngot:  %s\nwant: %s", got, wantStream)
	}
	after, _ := searchRows(t)
	if n := len(after) - len(before); n != 2 {
		t.Fatalf("passthrough search rows=%d, want 2 (1 whole + 1 stream)", n)
	}

	mode = "plain"
	if got := post(`{"model":"deepseek-flash","max_tokens":100,"messages":[{"role":"user","content":"hi"}]}`); got != searchlessReply {
		t.Fatalf("plain passthrough modified:\ngot:  %s\nwant: %s", got, searchlessReply)
	}
}

// A translated self-searching upstream (Responses web_search_call items)
// serving an Anthropic client reports server_tool_use.web_search_requests in
// the Anthropic reply's usage (#9584).
func TestTranslatedSearchUsageToldOnAnthropic(t *testing.T) {
	fresh(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			io.WriteString(w, `{"data":[{"id":"gpt-search"}]}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, responsesNativeStream)
	}))
	t.Cleanup(srv.Close)
	searchesOn(t, provider.Responses, srv.URL)
	save(t, provider.Provider{ID: "oai", Name: "OAI", Key: "k", Responses: srv.URL + "/v1", Models: []string{"gpt-search"}})

	h := New().Handler()
	if su := startUsage(Usage{Input: 10, searches: 2}, nil); su.ServerToolUse != nil {
		t.Fatalf("startUsage leaked ServerToolUse into message_start: %+v", su)
	}

	for _, stream := range []bool{false, true} {
		streamVal := "false"
		if stream {
			streamVal = "true"
		}
		body := `{"model":"oai/gpt-search","max_tokens":100,"stream":` + streamVal + `,"tools":[{"type":"web_search_20250305","name":"web_search"}],"messages":[{"role":"user","content":"find it"}]}`
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("stream=%v: http %d: %s", stream, rec.Code, rec.Body.String())
		}
		_, finalU := extractFinalAnthropicUsage(t, stream, rec.Body.String())
		stu, ok := finalU["server_tool_use"].(map[string]any)
		if !ok || stu["web_search_requests"] != float64(2) {
			t.Fatalf("stream=%v: usage=%v, want server_tool_use.web_search_requests=2", stream, finalU)
		}
	}
}
