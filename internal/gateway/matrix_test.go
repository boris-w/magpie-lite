package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/boris-w/magpie-lite/internal/config"
)

// Wire fixtures use real JSON shapes. Each endpoint reports eight input
// tokens (two cached) and three output tokens including any reasoning.
type wireCase struct {
	proto                                     config.Protocol
	path, auth, request, reply, sse, terminal string
}

var wires = []wireCase{
	{config.Chat, "/v1/chat/completions", "Authorization",
		`{"model":"p/sample","messages":[{"role":"user","content":"hello"}]}`,
		`{"id":"c","choices":[{"message":{"role":"assistant","content":"world"},"finish_reason":"stop"}],"usage":{"prompt_tokens":8,"completion_tokens":3,"prompt_tokens_details":{"cached_tokens":2}}}`,
		sse(`data: {"id":"c","choices":[{"delta":{"content":"world"}}],"usage":{"prompt_tokens":8,"prompt_cache_hit_tokens":2}}`,
			`data: {"id":"c","choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":8,"completion_tokens":3}}`,
			`data: [DONE]`), "[DONE]"},
	{config.Responses, "/v1/responses", "Authorization",
		`{"model":"p/sample","input":"hello"}`,
		`{"id":"r","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"world"}]}],"usage":{"input_tokens":8,"output_tokens":3,"input_tokens_details":{"cached_tokens":2}}}`,
		sse(`data: {"type":"response.created","response":{"id":"r"}}`,
			`data: {"type":"response.output_text.delta","delta":"world"}`,
			`data: {"type":"response.completed","response":{"id":"r","status":"completed","usage":{"input_tokens":8,"output_tokens":3,"input_tokens_details":{"cached_tokens":2}}}}`), "response.completed"},
	{config.Anthropic, "/v1/messages", "X-Api-Key",
		`{"model":"p/sample","max_tokens":32,"messages":[{"role":"user","content":"hello"}]}`,
		`{"id":"a","type":"message","content":[{"type":"text","text":"world"}],"stop_reason":"end_turn","usage":{"input_tokens":6,"cache_read_input_tokens":2,"output_tokens":3}}`,
		sse(`data: {"type":"message_start","message":{"id":"a","usage":{"input_tokens":6,"cache_read_input_tokens":2}}}`,
			`data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"world"}}`,
			`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":3}}`,
			`data: {"type":"message_stop"}`), "message_stop"},
	{config.Gemini, "/v1beta/models/sample:generateContent", "X-Goog-Api-Key",
		`{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`,
		`{"responseId":"g","candidates":[{"content":{"role":"model","parts":[{"text":"world"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":8,"cachedContentTokenCount":2,"candidatesTokenCount":2,"thoughtsTokenCount":1}}`,
		sse(`data: {"responseId":"g","candidates":[{"content":{"role":"model","parts":[{"text":"world"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":8,"cachedContentTokenCount":2,"candidatesTokenCount":2,"thoughtsTokenCount":1}}`), "finishReason"},
}

func (wc wireCase) pathFor(stream bool) string {
	if wc.proto == config.Gemini && stream {
		return "/v1beta/models/sample:streamGenerateContent?alt=sse"
	}
	return wc.path
}
func authValue(header, key string) string {
	if header == "Authorization" {
		return "Bearer " + key
	}
	return key
}
func TestWires(t *testing.T) {
	for _, from := range wires {
		for _, to := range wires {
			for _, stream := range []bool{true, false} {
				for _, jsonOnly := range []bool{false, true} {
					if from.proto == to.proto && jsonOnly {
						continue
					}
					t.Run(fmt.Sprintf("%s-%s/stream=%t/jsonOnly=%t", from.proto, to.proto, stream, jsonOnly), func(t *testing.T) {
						toStream := stream || from.proto != to.proto
						f := &fake{t: t, reply: to.sse}
						if !toStream || jsonOnly {
							f.ctype = "application/json"
							f.reply = to.reply
						}
						up := httptest.NewServer(f)
						defer up.Close()
						p := config.Provider{ID: "p", Protocol: to.proto, BaseURL: up.URL, Key: "vendor-fixture", Models: []string{"sample"}}
						srv := testServer(t, []config.Provider{p})
						path, body := from.pathFor(stream), from.request
						if from.proto == config.Gemini {
							path = strings.Replace(path, "/models/sample", "/models/p/sample", 1)
						} else if stream {
							body = `{"stream":true,` + body[1:]
						}
						req := httptest.NewRequest("POST", path, strings.NewReader(body))
						req.Header.Set(from.auth, authValue(from.auth, srv.store.Load().GatewayKey))
						req.Header.Set("Cookie", "private")
						req.Header.Set("X-Magpie-Admin", "private")
						w := httptest.NewRecorder()
						srv.Handler().ServeHTTP(w, req)
						if w.Code != 200 || !strings.Contains(w.Body.String(), "world") {
							t.Fatalf("got %d %s", w.Code, w.Body.String())
						}
						if f.path != strings.Split(to.pathFor(toStream), "?")[0] || f.head.Get(to.auth) != authValue(to.auth, p.Key) {
							t.Fatalf("wrong auth or upstream path %s", f.path)
						}
						for _, h := range []string{"Cookie", "X-Magpie-Admin", "X-Api-Key", "X-Goog-Api-Key", "Authorization"} {
							if h != to.auth && f.head.Get(h) != "" {
								t.Errorf("unexpected header %s", h)
							}
						}
						if !json.Valid(f.got) || !strings.Contains(string(f.got), "hello") || strings.Contains(string(f.got), "p/sample") {
							t.Errorf("bad upstream body %s", f.got)
						}
						if to.proto != config.Gemini && !strings.Contains(string(f.got), `"model":"sample"`) {
							t.Errorf("missing upstream ID %s", f.got)
						}
						if stream {
							if !strings.Contains(w.Body.String(), from.terminal) || !strings.Contains(w.Header().Get("Content-Type"), "text/event-stream") {
								t.Errorf("bad stream %s", w.Body.String())
							}
						} else if !json.Valid(w.Body.Bytes()) {
							t.Errorf("bad JSON %s", w.Body.String())
						}
						if from.proto == to.proto && w.Body.String() != f.reply {
							t.Error("native wire changed")
						}
						st := srv.Stats()
						if st.Requests != 1 || st.Input != 8 || st.Output != 3 || st.Failed != 0 || st.Recent[0].Target != "p/sample" {
							t.Errorf("accounting: %+v", st)
						}
					})
				}
			}
		}
	}
}

func TestDiscover(t *testing.T) {
	for _, w := range wires {
		t.Run(string(w.proto), func(t *testing.T) {
			up := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				expected := "/v1/models"
				if w.proto == config.Gemini {
					expected = "/v1beta/models"
				}
				if r.URL.Path != expected || r.Method != "GET" || r.Header.Get(w.auth) != authValue(w.auth, "test-key") {
					t.Error("bad request")
				}
				if w.proto == config.Gemini {
					io.WriteString(rw, `{"models":[{"name":"models/b"},{"name":"models/a"}]}`)
				} else {
					io.WriteString(rw, `{"data":[{"id":"b"},{"id":"a"},{"id":"b"},{"id":"bad id"}]}`)
				}
			}))
			defer up.Close()
			p := config.Provider{ID: "p", Protocol: w.proto, BaseURL: up.URL, Key: "test-key", Models: []string{"x"}}
			srv := testServer(t, []config.Provider{p})
			got, err := srv.Discover(t.Context(), srv.store.Load().Redacted().Providers[0])
			if err != nil || strings.Join(got, ",") != "a,b" {
				t.Errorf("got %v err %v", got, err)
			}
			if srv.store.Load().Providers[0].Models[0] != "x" {
				t.Fatal("discovery must not change the catalog")
			}
		})
	}
}
