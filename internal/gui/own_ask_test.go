package gui

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// ownAskUp is a vendor's fake that records each request's path and body
// and answers with reply(path, body).
type ownAskUp struct {
	mu     sync.Mutex
	paths  []string
	bodies []map[string]any
}

func (u *ownAskUp) server(t *testing.T, reply func(path string, body map[string]any) string) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		u.mu.Lock()
		u.paths = append(u.paths, r.URL.Path)
		u.bodies = append(u.bodies, body)
		u.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, reply(r.URL.Path, body))
	}))
	t.Cleanup(s.Close)
	return s
}

func (u *ownAskUp) take() ([]string, []map[string]any) {
	u.mu.Lock()
	defer u.mu.Unlock()
	p, b := u.paths, u.bodies
	u.paths, u.bodies = nil, nil
	return p, b
}

func chatReply(text, finish string) string {
	b, _ := json.Marshal(map[string]any{"id": "c1", "object": "chat.completion", "model": "m",
		"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": text}, "finish_reason": finish}},
		"usage":   map[string]any{"prompt_tokens": 9, "completion_tokens": 3, "total_tokens": 12}})
	return string(b)
}

func pickTranslate(t *testing.T, v string) {
	t.Helper()
	st := settings.Load()
	st.Translate = v
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
}

// Timzevk on X: the listings' translation went to a Chat Completions
// provider added by its address as Anthropic's Messages, which the
// gateway translated to Chat with a prompt_cache_key the vendor's own
// clients never send, and the vendor answered every one 400 while a
// client's own Chat request got 200. magpie's own ask now goes in the
// API the provider is asked the model on, relayed as written: Chat to a
// Chat provider, Responses to a Responses one, Messages to Anthropic's.
func TestOwnAskInTheProvidersAPI(t *testing.T) {
	sandboxHome(t)
	var u ownAskUp
	up := u.server(t, func(path string, body map[string]any) string {
		switch {
		case strings.HasSuffix(path, "/chat/completions"):
			return chatReply("<think>\nthe user wants Chinese\n</think>\n\n[\"读取 PDF。\"]", "stop")
		case strings.HasSuffix(path, "/responses"):
			b, _ := json.Marshal(map[string]any{"id": "r1", "object": "response", "status": "completed", "model": body["model"],
				"output": []map[string]any{
					{"type": "reasoning", "id": "rs1", "summary": []any{}},
					{"type": "message", "id": "m1", "role": "assistant", "status": "completed", "content": []map[string]any{{"type": "output_text", "text": "[\"读取 PDF。\"]", "annotations": []any{}}}}},
				"usage": map[string]any{"input_tokens": 9, "output_tokens": 3, "total_tokens": 12}})
			return string(b)
		}
		return `{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"[\"读取 PDF。\"]"}],"stop_reason":"end_turn","usage":{"input_tokens":9,"output_tokens":3}}`
	})
	for _, p := range []provider.Provider{
		{ID: "idx", Name: "Index", Chat: up.URL + "/v1", Models: []string{"Index-Translate-35B-A3B"}, Key: "k"},
		{ID: "resp", Name: "Resp", Responses: up.URL + "/v1", Models: []string{"r-model"}, Key: "k"},
		{ID: "anth", Name: "Anth", Anthropic: up.URL, Models: []string{"a-model"}, Key: "k"},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	prev := served.Swap(gateway.New())
	t.Cleanup(func() { served.Store(prev) })
	gw := served.Load()

	for _, c := range []struct {
		model, path string
		proto       provider.Protocol
	}{
		{"idx/Index-Translate-35B-A3B", "/v1/chat/completions", provider.Chat},
		{"resp/r-model", "/v1/responses", provider.Responses},
		{"anth/a-model", "/v1/messages", provider.Anthropic},
	} {
		if got := gw.AskProtocol(c.model); got != c.proto {
			t.Fatalf("%s asked on %s, want %s", c.model, got, c.proto)
		}
		pickTranslate(t, c.model)
		reply, err := translateAbout(context.Background(), "SYS", "USER")
		if err != nil || reply != `["读取 PDF。"]` {
			t.Fatalf("%s: %q %v", c.model, reply, err)
		}
		paths, bodies := u.take()
		if len(paths) != 1 || paths[0] != c.path {
			t.Fatalf("%s went to %q, want %s", c.model, paths, c.path)
		}
		b := bodies[0]
		if _, ok := b["prompt_cache_key"]; ok {
			t.Fatalf("%s was sent a prompt_cache_key its own clients don't send: %v", c.model, b)
		}
		raw, _ := json.Marshal(b)
		switch c.proto {
		case provider.Chat:
			msgs, _ := b["messages"].([]any)
			if len(msgs) != 2 || !strings.Contains(string(raw), `"content":"SYS","role":"system"`) || !strings.Contains(string(raw), `"content":"USER","role":"user"`) {
				t.Fatalf("chat body %s", raw)
			}
		case provider.Responses:
			if b["instructions"] != "SYS" || !strings.Contains(string(raw), `"USER"`) {
				t.Fatalf("responses body %s", raw)
			}
		case provider.Anthropic:
			if b["system"] == nil || !strings.Contains(string(raw), `"USER"`) {
				t.Fatalf("messages body %s", raw)
			}
		}
	}
}
