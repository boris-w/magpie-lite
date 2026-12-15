package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// DeepSeek's real Anthropic SSE shape when deepseek_web_search + deepseek_read_url
// run: inline input on content_block_start, open_page -> web_fetch_tool_result
// (empty document data + signature), search (queries[]) -> web_search_tool_result.
var deepSeekWebToolsStream = sse(
	`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_ds1","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":100,"output_tokens":1}}}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"server_tool_use","id":"srvtoolu_ds_00_open","name":"deepseek_web_search","input":{"action":"open_page","url":"https://example.com/page"},"caller":{"type":"direct"},"kind":"deep_search"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":1,"content_block":{"type":"server_tool_use","id":"srvtoolu_ds_01_search","name":"deepseek_web_search","input":{"action":"search","queries":["alpha query","beta query"]},"caller":{"type":"direct"},"kind":"deep_search"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":1}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":2,"content_block":{"type":"web_fetch_tool_result","tool_use_id":"srvtoolu_ds_00_open","content":{"type":"web_fetch_result","url":"https://example.com/page","content":{"type":"document","source":{"type":"text","media_type":"text/plain","data":""},"title":"Example Page"},"published_at":null},"kind":"deep_search","signature":"SEALED_PAGE_SIG"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":2}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":3,"content_block":{"type":"web_search_tool_result","tool_use_id":"srvtoolu_ds_01_search","content":[{"type":"web_search_result","title":"Example Hit","url":"https://example.com/hit","encrypted_content":"SEALED_HIT","page_age":null}],"kind":"deep_search"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":3}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":4,"content_block":{"type":"server_tool_use","id":"srvtoolu_rl_00","name":"deepseek_read_url","input":{"action":"read_link","url":"https://example.com/pasted"},"caller":{"type":"direct"},"kind":"read_link"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":4}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":5,"content_block":{"type":"web_fetch_tool_result","tool_use_id":"srvtoolu_rl_00","content":{"type":"web_fetch_result","url":"https://example.com/pasted","content":{"type":"document","source":{"type":"text","media_type":"text/plain","data":""},"title":"Pasted"},"published_at":null},"kind":"read_link","signature":"SEALED_LINK_SIG"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":5}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":6,"content_block":{"type":"text","text":""}}`,
	`event: content_block_delta`+"\n"+`data: {"type":"content_block_delta","index":6,"delta":{"type":"text_delta","text":"Read it."}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":6}`,
	`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":42}}`,
	`event: message_stop`+"\n"+`data: {"type":"message_stop"}`)

const deepSeekWebToolsWhole = `{"id":"msg_ds2","type":"message","role":"assistant","model":"deepseek-flash","content":[` +
	`{"type":"server_tool_use","id":"srvtoolu_ds_00_open","name":"deepseek_web_search","input":{"action":"open_page","url":"https://example.com/page"},"kind":"deep_search"},` +
	`{"type":"server_tool_use","id":"srvtoolu_ds_01_find","name":"deepseek_web_search","input":{"action":"find_in_page","url":"","pattern":"SearchFetch"},"kind":"deep_search"},` +
	`{"type":"server_tool_use","id":"srvtoolu_ds_02_search","name":"deepseek_web_search","input":{"action":"search","queries":["gamma query"]},"kind":"deep_search"},` +
	`{"type":"web_search_tool_result","tool_use_id":"srvtoolu_ds_02_search","content":[{"type":"web_search_result","title":"Gamma","url":"https://example.com/gamma","encrypted_content":"SEALED"}]},` +
	`{"type":"server_tool_use","id":"srvtoolu_rl_00","name":"deepseek_read_url","input":{"action":"read_link","url":"https://example.com/link"},"kind":"read_link"},` +
	`{"type":"text","text":"Whole answer."}` +
	`],"stop_reason":"end_turn","usage":{"input_tokens":50,"output_tokens":10}}`

func newDeepSeekTestServer(t *testing.T, f *fake, ps ...provider.Provider) *Server {
	t.Helper()
	fresh(t)
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)
	for _, p := range ps {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	s := New()
	addr := strings.TrimPrefix(up.URL, "http://")
	s.client = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}}}
	return s
}

func setSearchFetch(t *testing.T, on bool) {
	t.Helper()
	st := settings.Load()
	st.SearchFetch = on
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
}

func setDeepSeekNativeFetch(t *testing.T, id string, on bool) {
	t.Helper()
	p, err := provider.Find(id)
	if err != nil {
		t.Fatal(err)
	}
	p.NativeFetch = on
	if err := provider.Save(*p); err != nil {
		t.Fatal(err)
	}
}

func parseTools(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var q struct {
		Tools []map[string]any `json:"tools"`
	}
	if err := json.Unmarshal(body, &q); err != nil {
		t.Fatalf("unmarshal upstream body %s: %v", body, err)
	}
	return q.Tools
}

func assertSwappedDeepSeekTools(t *testing.T, body []byte) {
	t.Helper()
	ts := parseTools(t, body)
	var gotClient []string
	dws, dru := 0, 0
	for _, tl := range ts {
		typ, _ := tl["type"].(string)
		if strings.HasPrefix(typ, "web_search") {
			t.Fatalf("upstream still received web_search* tool: %v (body=%s)", tl, body)
		}
		switch typ {
		case "deepseek_web_search":
			dws++
			if name, _ := tl["name"].(string); name != "deepseek_web_search" {
				t.Fatalf("deepseek_web_search must carry name=deepseek_web_search: %v", tl)
			}
			if len(tl) != 2 {
				t.Fatalf("deepseek_web_search has extra fields: %v", tl)
			}
		case "deepseek_read_url":
			dru++
			if name, _ := tl["name"].(string); name != "deepseek_read_url" {
				t.Fatalf("deepseek_read_url must carry name=deepseek_read_url: %v", tl)
			}
			if len(tl) != 2 {
				t.Fatalf("deepseek_read_url has extra fields: %v", tl)
			}
		default:
			name, _ := tl["name"].(string)
			gotClient = append(gotClient, name)
		}
	}
	if dws != 1 || dru != 1 {
		t.Fatalf("want 1 deepseek_web_search + 1 deepseek_read_url, got dws=%d dru=%d in tools=%v", dws, dru, ts)
	}
	if len(gotClient) != 0 {
		t.Fatalf("swapped request must carry no client tools, got %v (all tools=%v)", gotClient, ts)
	}
}

func TestDeepSeekWebToolsPassthroughSwap(t *testing.T) {
	f := &fake{t: t, reply: deepSeekWebToolsStream}
	s := newDeepSeekTestServer(t, f, provider.Provider{
		ID: "ds", Preset: "deepseek", Name: "DeepSeek", Key: "k",
		Anthropic:   "http://api.deepseek.com/anthropic",
		Models:      []string{"deepseek-flash", "deepseek-v4.1-flash-1017"},
		NativeFetch: true,
	})
	setSearchFetch(t, false)

	const wsTool = `{"type":"web_search_20250305","name":"web_search","max_uses":5}`
	const msgs = `"messages":[{"role":"user","content":"read https://example.com/page"}]`

	cases := []struct {
		name      string
		body      string
		markThink bool
	}{
		{
			name: "flash thinking enabled without client tools",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,"thinking":{"type":"enabled","budget_tokens":4096},"tools":[` + wsTool + `],` + msgs + `}`,
		},
		{
			name: "v4.1-flash prefix with tool_choice auto without client tools",
			body: `{"model":"ds/deepseek-v4.1-flash-1017","max_tokens":4096,"stream":true,"thinking":{"type":"enabled","budget_tokens":4096},"tool_choice":{"type":"auto"},"tools":[` + wsTool + `],` + msgs + `}`,
		},
		{
			name: "flash thinking adaptive without client tools",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,"thinking":{"type":"adaptive"},"tools":[` + wsTool + `],` + msgs + `}`,
		},
		{
			name:      "flash thinking enabled by magpie thinkingNeeded without client tools",
			body:      `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,"thinking":{"type":"disabled"},"tools":[` + wsTool + `],` + msgs + `}`,
			markThink: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.markThink {
				s.markUnfit("ds", thinkingNeeded("deepseek-flash"), provider.Anthropic)
				t.Cleanup(func() {
					s.mu.Lock()
					delete(s.unfit, "ds\x00"+thinkingNeeded("deepseek-flash")+"\x00"+string(provider.Anthropic))
					s.mu.Unlock()
				})
			}
			f.got = nil
			code, reply := postTo(t, s, "/v1/messages", c.body)
			if code != 200 {
				t.Fatalf("status=%d reply=%s", code, reply)
			}
			assertSwappedDeepSeekTools(t, f.got)
			// DeepSeek's server blocks must reach the Anthropic client unchanged.
			for _, want := range []string{`"name":"deepseek_web_search"`, `"name":"deepseek_read_url"`, `"signature":"SEALED_PAGE_SIG"`, `"encrypted_content":"SEALED_HIT"`} {
				if !strings.Contains(reply, want) {
					t.Errorf("client reply missing raw DeepSeek block fragment %s\nreply=%s", want, reply)
				}
			}
		})
	}
}

func TestDeepSeekWebToolsPassthroughGuardsByteForByte(t *testing.T) {
	f := &fake{t: t, reply: deepSeekWebToolsStream}
	s := newDeepSeekTestServer(t, f,
		provider.Provider{
			ID: "ds", Preset: "deepseek", Name: "DeepSeek", Key: "k",
			Anthropic: "http://api.deepseek.com/anthropic",
			Models:    []string{"deepseek-flash", "deepseek-v4-pro"},
		},
		provider.Provider{
			ID: "relay", Preset: "deepseek", Name: "Relay", Key: "k", Searches: true,
			Anthropic: "http://relay.example.com/anthropic",
			Models:    []string{"deepseek-flash"},
		},
	)

	const clientTool = `{"name":"get_time","description":"Get time","input_schema":{"type":"object","properties":{}}}`
	const fetchTool = `{"name":"fetch_url","description":"Fetch a URL","input_schema":{"type":"object","properties":{"url":{"type":"string"}}}}`
	const webFetchTool = `{"name":"WebFetch","description":"Fetch a URL","input_schema":{"type":"object","properties":{"url":{"type":"string"}}}}`
	const wsTool = `{"type":"web_search_20250305","name":"web_search","max_uses":5}`
	const wsAllowed = `{"type":"web_search_20250305","name":"web_search","max_uses":5,"allowed_domains":["docs.python.org"]}`
	const wsBlocked = `{"type":"web_search_20250305","name":"web_search","max_uses":5,"blocked_domains":["example.com"]}`
	const otherServerTool = `{"type":"web_fetch_20250910","name":"web_fetch"}`
	const msgs = `"messages":[{"role":"user","content":"hello"}]`
	const thinkOn = `"thinking":{"type":"enabled","budget_tokens":4096}`

	send := func(ctx context.Context, body string) []byte {
		t.Helper()
		f.got = nil
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		return slices.Clone(f.got)
	}

	// Switch off (even with global SearchFetch on): even an otherwise fully eligible request must stay untouched.
	t.Run("nativeFetch off", func(t *testing.T) {
		setSearchFetch(t, true)
		setDeepSeekNativeFetch(t, "ds", false)
		body := `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"output_config":{"effort":"max"},"tools":[` + wsTool + `],` + msgs + `}`
		got := send(context.Background(), body)
		if bytes.Contains(got, []byte("deepseek_web_search")) || bytes.Contains(got, []byte("deepseek_read_url")) {
			t.Fatalf("converted with NativeFetch off: %s", got)
		}
		if !bytes.Contains(got, []byte("web_search_20250305")) {
			t.Fatalf("lost web_search_20250305 with NativeFetch off: %s", got)
		}
		if gotEffort := gjson.GetBytes(got, "output_config.effort").String(); gotEffort != "max" {
			t.Fatalf("unswapped request lost output_config.effort=%q: %s", gotEffort, got)
		}
	})

	// Direct unit check on withDeepSeekWebTools: client tools (top-level or deferred)
	// and thinking off never swap, returning the input slice byte-for-byte unchanged.
	t.Run("withDeepSeekWebTools skips client tools and thinking off byte-for-byte", func(t *testing.T) {
		dsOn := provider.Provider{ID: "ds", Preset: "deepseek", Anthropic: "https://api.deepseek.com/anthropic", NativeFetch: true}
		for _, tc := range []struct{ name, body string }{
			{
				name: "client tool with thinking enabled",
				body: `{"model":"deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"output_config":{"effort":"max"},"tools":[` + wsTool + `,` + clientTool + `],` + msgs + `}`,
			},
			{
				name: "deferred client tool only with thinking enabled",
				body: `{"model":"deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"output_config":{"effort":"high"},"tools":[` + wsTool + `],"messages":[{"role":"user","content":[{"type":"tool_addition","tool":{"type":"tool_definition","definition":{"name":"get_time","description":"time","input_schema":{"type":"object"}}}},{"type":"text","text":"hi"}]}]}`,
			},
			{
				name: "thinking disabled without client tools",
				body: `{"model":"deepseek-flash","max_tokens":4096,"stream":true,"thinking":{"type":"disabled"},"tools":[` + wsTool + `],` + msgs + `}`,
			},
			{
				name: "thinking omitted without client tools",
				body: `{"model":"deepseek-flash","max_tokens":4096,"stream":true,"tools":[` + wsTool + `],` + msgs + `}`,
			},
			{
				name: "thinking disabled with client tool",
				body: `{"model":"deepseek-flash","max_tokens":4096,"stream":true,"thinking":{"type":"disabled"},"tools":[` + wsTool + `,` + clientTool + `],` + msgs + `}`,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				raw := []byte(tc.body)
				got, swapped := withDeepSeekWebTools(context.Background(), dsOn, provider.Anthropic, "deepseek-flash", raw)
				if swapped || !bytes.Equal(got, raw) {
					t.Fatalf("withDeepSeekWebTools swapped=%v altered body:\nwant: %s\ngot:  %s", swapped, raw, got)
				}
			})
		}
	})

	// Every remaining passthrough guard is verified byte-for-byte against NativeFetch=false.
	cases := []struct {
		name string
		ctx  context.Context
		body string
	}{
		{
			name: "deepseek-v4-pro",
			body: `{"model":"ds/deepseek-v4-pro","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `],` + msgs + `}`,
		},
		{
			name: "non-DeepSeek host",
			body: `{"model":"relay/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `],` + msgs + `}`,
		},
		{
			name: "client brings fetch_url",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `,` + fetchTool + `],` + msgs + `}`,
		},
		{
			name: "client brings WebFetch",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `,` + webFetchTool + `],` + msgs + `}`,
		},
		{
			name: "client brings deferred WebFetch via tool_addition",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `],"messages":[{"role":"user","content":[{"type":"tool_addition","tool":{"type":"tool_definition","definition":{"name":"WebFetch","description":"Fetch","input_schema":{"type":"object"}}}},{"type":"text","text":"hi"}]}]}`,
		},
		{
			name: "allowed_domains set",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsAllowed + `],` + msgs + `}`,
		},
		{
			name: "blocked_domains set",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsBlocked + `],` + msgs + `}`,
		},
		{
			name: "tool_choice none",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tool_choice":{"type":"none"},"tools":[` + wsTool + `],` + msgs + `}`,
		},
		{
			name: "tool_choice any",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tool_choice":{"type":"any"},"tools":[` + wsTool + `],` + msgs + `}`,
		},
		{
			name: "tool_choice forced tool",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tool_choice":{"type":"tool","name":"web_search"},"tools":[` + wsTool + `],` + msgs + `}`,
		},
		{
			name: "magpie searcher sub-request",
			ctx:  context.WithValue(context.Background(), searchingKey{}, true),
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `],` + msgs + `}`,
		},
		{
			name: "another server tool alongside web_search",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `,` + otherServerTool + `],` + msgs + `}`,
		},
		{
			name: "client function named web_search without server web_search",
			body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[{"name":"web_search","description":"search","input_schema":{"type":"object","properties":{"query":{"type":"string"}}}}],` + msgs + `}`,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := c.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			setSearchFetch(t, false)
			setDeepSeekNativeFetch(t, "ds", false)
			setDeepSeekNativeFetch(t, "relay", false)
			baseline := send(ctx, c.body)
			setDeepSeekNativeFetch(t, "ds", true)
			setDeepSeekNativeFetch(t, "relay", true)
			got := send(ctx, c.body)
			if !bytes.Equal(got, baseline) {
				t.Fatalf("upstream body changed when guard should hold:\nwant: %s\ngot:  %s", baseline, got)
			}
			if bytes.Contains(got, []byte("deepseek_web_search")) || bytes.Contains(got, []byte("deepseek_read_url")) {
				t.Fatalf("unexpected deepseek web tools in body: %s", got)
			}
		})
	}
}

func TestDeepSeekWebToolsTranslatedPaths(t *testing.T) {
	f := &fake{t: t, reply: deepSeekWebToolsStream}
	// Anthropic-only DeepSeek provider so Chat and Responses inbound requests
	// translate through buildAnthropic to DeepSeek's Anthropic endpoint.
	s := newDeepSeekTestServer(t, f, provider.Provider{
		ID: "ds", Preset: "deepseek", Name: "DeepSeek", Key: "k",
		Anthropic: "http://api.deepseek.com/anthropic",
		Models:    []string{"deepseek-flash", "deepseek-v4-pro"},
	})

	const chatFn = `{"type":"function","function":{"name":"get_time","description":"Get time","parameters":{"type":"object","properties":{}}}}`
	const chatFetch = `{"type":"function","function":{"name":"fetch_url","description":"Fetch","parameters":{"type":"object","properties":{"url":{"type":"string"}}}}}`
	const respFn = `{"type":"function","name":"get_time","description":"Get time","parameters":{"type":"object","properties":{}}}`
	const respFetch = `{"type":"function","name":"fetch_url","description":"Fetch","parameters":{"type":"object","properties":{"url":{"type":"string"}}}}`

	t.Run("chat thinking on without client tools converts and logs search", func(t *testing.T) {
		setSearchFetch(t, false)
		setDeepSeekNativeFetch(t, "ds", true)
		before := len(searchRowsNow(t))
		f.got = nil
		code, reply := postTo(t, s, "/v1/chat/completions",
			`{"model":"ds/deepseek-flash","stream":true,"reasoning_effort":"high","web_search_options":{},"messages":[{"role":"user","content":"search something"}]}`)
		if code != 200 {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		assertSwappedDeepSeekTools(t, f.got)
		if got := gjson.GetBytes(f.got, "output_config.effort").String(); got != "high" {
			t.Fatalf("translated swapped Chat request output_config.effort = %q, want high: %s", got, f.got)
		}
		if got := len(searchRowsNow(t)) - before; got != 1 {
			t.Fatalf("search rows logged = %d, want 1", got)
		}
	})

	t.Run("chat thinking on with client tool uses web_search_20250305 + web_fetch (no native swap)", func(t *testing.T) {
		setSearchFetch(t, false)
		setDeepSeekNativeFetch(t, "ds", true)
		f.got = nil
		body := `{"model":"ds/deepseek-flash","stream":true,"reasoning_effort":"high","web_search_options":{},"tools":[` + chatFn + `],"messages":[{"role":"user","content":"search something"}]}`
		if code, reply := postTo(t, s, "/v1/chat/completions", body); code != 200 {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		toolsRaw := gjson.GetBytes(f.got, "tools").Raw
		if strings.Contains(toolsRaw, "deepseek_web_search") || !strings.Contains(toolsRaw, `"type":"web_search_20250305"`) || !strings.Contains(toolsRaw, `"name":"web_fetch"`) {
			t.Fatalf("expected web_search_20250305 + web_fetch, got: %s", toolsRaw)
		}
	})

	t.Run("chat thinking off without client tools uses web_search_20250305 + web_fetch (no native swap)", func(t *testing.T) {
		setSearchFetch(t, false)
		setDeepSeekNativeFetch(t, "ds", true)
		f.got = nil
		code, reply := postTo(t, s, "/v1/chat/completions",
			`{"model":"ds/deepseek-flash","stream":true,"reasoning_effort":"none","web_search_options":{},"messages":[{"role":"user","content":"search something"}]}`)
		if code != 200 {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		toolsRaw := gjson.GetBytes(f.got, "tools").Raw
		if strings.Contains(toolsRaw, "deepseek_web_search") || !strings.Contains(toolsRaw, `"type":"web_search_20250305"`) || !strings.Contains(toolsRaw, `"name":"web_fetch"`) {
			t.Fatalf("expected web_search_20250305 + web_fetch, got: %s", toolsRaw)
		}
	})

	t.Run("chat with client fetch tool stays byte-for-byte unchanged", func(t *testing.T) {
		body := `{"model":"ds/deepseek-flash","stream":true,"reasoning_effort":"high","web_search_options":{},"tools":[` + chatFetch + `],"messages":[{"role":"user","content":"search something"}]}`
		setDeepSeekNativeFetch(t, "ds", false)
		f.got = nil
		if code, reply := postTo(t, s, "/v1/chat/completions", body); code != 200 {
			t.Fatalf("baseline status=%d reply=%s", code, reply)
		}
		baseline := slices.Clone(f.got)
		setDeepSeekNativeFetch(t, "ds", true)
		f.got = nil
		if code, reply := postTo(t, s, "/v1/chat/completions", body); code != 200 {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		if !bytes.Equal(f.got, baseline) {
			t.Fatalf("body changed:\nwant: %s\ngot:  %s", baseline, f.got)
		}
	})

	t.Run("responses thinking on without client tools converts and emits web_search_call", func(t *testing.T) {
		setSearchFetch(t, false)
		setDeepSeekNativeFetch(t, "ds", true)
		f.got = nil
		code, reply := postTo(t, s, "/v1/responses",
			`{"model":"ds/deepseek-flash","stream":true,"reasoning":{"effort":"high"},"tools":[{"type":"web_search"}],"input":"search something"}`)
		if code != 200 {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		assertSwappedDeepSeekTools(t, f.got)
		if got := gjson.GetBytes(f.got, "output_config.effort").String(); got != "high" {
			t.Fatalf("translated swapped Responses request output_config.effort = %q, want high: %s", got, f.got)
		}
		if !strings.Contains(reply, `"type":"web_search_call"`) || !strings.Contains(reply, `alpha query; beta query`) {
			t.Fatalf("responses stream missing translated KSearch from deepseek_web_search:\n%s", reply)
		}
	})

	t.Run("responses thinking off without client tools uses web_search_20250305 + web_fetch", func(t *testing.T) {
		setSearchFetch(t, false)
		setDeepSeekNativeFetch(t, "ds", true)
		f.got = nil
		code, reply := postTo(t, s, "/v1/responses",
			`{"model":"ds/deepseek-flash","stream":true,"tools":[{"type":"web_search"}],"input":"search something"}`)
		if code != 200 {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		toolsRaw := gjson.GetBytes(f.got, "tools").Raw
		if strings.Contains(toolsRaw, "deepseek_web_search") || !strings.Contains(toolsRaw, `"type":"web_search_20250305"`) || !strings.Contains(toolsRaw, `"name":"web_fetch"`) {
			t.Fatalf("expected web_search_20250305 + web_fetch, got: %s", toolsRaw)
		}
	})

	t.Run("responses with client tool uses web_search_20250305 + web_fetch", func(t *testing.T) {
		setSearchFetch(t, false)
		setDeepSeekNativeFetch(t, "ds", true)
		f.got = nil
		body := `{"model":"ds/deepseek-flash","stream":true,"reasoning":{"effort":"high"},"tools":[{"type":"web_search"},` + respFn + `],"input":"search"}`
		if code, reply := postTo(t, s, "/v1/responses", body); code != 200 {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		toolsRaw := gjson.GetBytes(f.got, "tools").Raw
		if strings.Contains(toolsRaw, "deepseek_web_search") || !strings.Contains(toolsRaw, `"type":"web_search_20250305"`) || !strings.Contains(toolsRaw, `"name":"web_fetch"`) {
			t.Fatalf("expected web_search_20250305 + web_fetch, got: %s", toolsRaw)
		}
	})

	t.Run("responses guards stay byte-for-byte unchanged", func(t *testing.T) {
		for _, c := range []struct{ name, body string }{
			{
				name: "client fetch tool",
				body: `{"model":"ds/deepseek-flash","stream":true,"reasoning":{"effort":"high"},"tools":[{"type":"web_search"},` + respFetch + `],"input":"search"}`,
			},
			{
				name: "allowed_domains in filters",
				body: `{"model":"ds/deepseek-flash","stream":true,"reasoning":{"effort":"high"},"tools":[{"type":"web_search","filters":{"allowed_domains":["docs.python.org"]}}],"input":"search"}`,
			},
			{
				name: "forced tool_choice required",
				body: `{"model":"ds/deepseek-flash","stream":true,"reasoning":{"effort":"high"},"tool_choice":"required","tools":[{"type":"web_search"}],"input":"search"}`,
			},
			{
				name: "v4-pro",
				body: `{"model":"ds/deepseek-v4-pro","stream":true,"reasoning":{"effort":"high"},"tools":[{"type":"web_search"}],"input":"search"}`,
			},
		} {
			t.Run(c.name, func(t *testing.T) {
				setSearchFetch(t, false)
				setDeepSeekNativeFetch(t, "ds", false)
				f.got = nil
				if code, reply := postTo(t, s, "/v1/responses", c.body); code != 200 {
					t.Fatalf("baseline status=%d reply=%s", code, reply)
				}
				baseline := slices.Clone(f.got)
				setDeepSeekNativeFetch(t, "ds", true)
				f.got = nil
				if code, reply := postTo(t, s, "/v1/responses", c.body); code != 200 {
					t.Fatalf("status=%d reply=%s", code, reply)
				}
				if !bytes.Equal(f.got, baseline) {
					t.Fatalf("body changed:\nwant: %s\ngot:  %s", baseline, f.got)
				}
			})
		}
	})
}

func searchRowsNow(t *testing.T) []string {
	t.Helper()
	rows, _ := searchRows(t)
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Provider + "/" + r.Model
	}
	return out
}

func TestDeepSeekWebToolsSearchTallyAndDecoder(t *testing.T) {
	t.Run("isSearchBlock distinguishes search from open_page, find_in_page and read_url", func(t *testing.T) {
		for _, c := range []struct {
			name string
			raw  string
			want bool
		}{
			{"standard web_search", `{"type":"server_tool_use","id":"s1","name":"web_search","input":{}}`, true},
			{"deepseek search action", `{"type":"server_tool_use","id":"s2","name":"deepseek_web_search","input":{"action":"search","queries":["go"]},"kind":"deep_search"}`, true},
			{"deepseek open_page", `{"type":"server_tool_use","id":"s3","name":"deepseek_web_search","input":{"action":"open_page","url":"https://example.com"},"kind":"deep_search"}`, false},
			{"deepseek find_in_page", `{"type":"server_tool_use","id":"s4","name":"deepseek_web_search","input":{"action":"find_in_page","url":"","pattern":"foo"},"kind":"deep_search"}`, false},
			{"deepseek read_url", `{"type":"server_tool_use","id":"s5","name":"deepseek_read_url","input":{"action":"read_link","url":"https://example.com"},"kind":"read_link"}`, false},
		} {
			if got := isSearchBlock(gjson.Parse(c.raw)); got != c.want {
				t.Errorf("%s: isSearchBlock = %v, want %v", c.name, got, c.want)
			}
		}
	})

	t.Run("searchTally counts deepseek_web_search on SSE, whole JSON, and delta-streamed blocks without usage.server_tool_use", func(t *testing.T) {
		// SSE stream (1 search + 1 open_page + 1 read_link, no usage.server_tool_use)
		var sseTally searchTally
		for line := range strings.SplitSeq(deepSeekWebToolsStream, "\n") {
			if d, ok := strings.CutPrefix(line, "data: "); ok {
				sseTally.see(provider.Anthropic, []byte(d))
			}
		}
		if got := sseTally.count(); got != 1 {
			t.Fatalf("SSE searchTally = %d, want 1", got)
		}

		// Whole JSON (1 search + 1 open_page + 1 find_in_page + 1 read_link, no usage.server_tool_use)
		var wholeTally searchTally
		wholeTally.see(provider.Anthropic, []byte(deepSeekWebToolsWhole))
		if got := wholeTally.count(); got != 1 {
			t.Fatalf("whole JSON searchTally = %d, want 1", got)
		}

		// Delta-streamed SSE (whole_stream.go shape: empty input on start, action in input_json_delta)
		var deltaTally searchTally
		for _, ev := range []string{
			`{"type":"content_block_start","index":0,"content_block":{"type":"server_tool_use","id":"id_open","name":"deepseek_web_search","input":{},"kind":"deep_search"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"action\":\"open_page\",\"url\":\"https://example.com\"}"}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"content_block_start","index":1,"content_block":{"type":"server_tool_use","id":"id_search","name":"deepseek_web_search","input":{},"kind":"deep_search"}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"action\":\"search\",\"queries\":[\"delta query\"]}"}}`,
			`{"type":"content_block_stop","index":1}`,
		} {
			deltaTally.see(provider.Anthropic, []byte(ev))
		}
		if got := deltaTally.count(); got != 1 {
			t.Fatalf("delta-streamed searchTally = %d, want 1", got)
		}
	})

	t.Run("anthropicDecoder emits KSearch for deepseek_web_search queries inline and delta-streamed, ignoring open_page/read_url", func(t *testing.T) {
		decodeStream := func(raw string) []Event {
			var dec anthropicDecoder
			dec.server = map[int]bool{}
			dec.whole = map[int]bool{}
			var out []Event
			for line := range strings.SplitSeq(raw, "\n") {
				if d, ok := strings.CutPrefix(line, "data: "); ok {
					if err := dec.decode(d, func(ev Event) {
						if ev.Kind == KSearch {
							out = append(out, ev)
						}
					}); err != nil {
						t.Fatalf("decode error: %v", err)
					}
				}
			}
			return out
		}

		inline := decodeStream(deepSeekWebToolsStream)
		if len(inline) != 1 || inline[0].Text != "alpha query; beta query" || len(inline[0].Hits) != 1 || inline[0].Hits[0].URL != "https://example.com/hit" {
			t.Fatalf("inline decode KSearch = %+v", inline)
		}

		deltaStream := sse(
			`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"server_tool_use","id":"d1","name":"deepseek_web_search","input":{}}}`,
			`event: content_block_delta`+"\n"+`data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"action\":\"search\",\"queries\":[\"q1\",\"q2\"]}"}}`,
			`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
			`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":1,"content_block":{"type":"web_search_tool_result","tool_use_id":"d1","content":[{"type":"web_search_result","title":"T","url":"https://example.com/d1"}]}}`,
			`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":1}`,
		)
		delta := decodeStream(deltaStream)
		if len(delta) != 1 || delta[0].Text != "q1; q2" || len(delta[0].Hits) != 1 || delta[0].Hits[0].URL != "https://example.com/d1" {
			t.Fatalf("delta decode KSearch = %+v", delta)
		}
	})

	t.Run("passthrough logs deepseek_web_search rows for SSE and whole JSON without usage.server_tool_use", func(t *testing.T) {
		fresh(t)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			if gjson.GetBytes(b, "stream").Bool() {
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, deepSeekWebToolsStream)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, deepSeekWebToolsWhole)
		}))
		defer srv.Close()
		if err := provider.Save(provider.Provider{
			ID: "ds", Preset: "deepseek", Name: "DeepSeek", Key: "k",
			Anthropic:   "http://api.deepseek.com/anthropic",
			Models:      []string{"deepseek-flash"},
			NativeFetch: true,
		}); err != nil {
			t.Fatal(err)
		}
		s := New()
		addr := strings.TrimPrefix(srv.URL, "http://")
		s.client = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		}}}
		setSearchFetch(t, false)
		for _, stream := range []bool{true, false} {
			before := len(searchRowsNow(t))
			body := `{"model":"ds/deepseek-flash","max_tokens":100,"stream":` + map[bool]string{true: "true", false: "false"}[stream] + `,"thinking":{"type":"enabled","budget_tokens":4096},"tools":[{"type":"web_search_20250305","name":"web_search"}],"messages":[{"role":"user","content":"search"}]}`
			if code, reply := postTo(t, s, "/v1/messages", body); code != 200 {
				t.Fatalf("stream=%v status=%d reply=%s", stream, code, reply)
			}
			if got := len(searchRowsNow(t)) - before; got != 1 {
				t.Fatalf("stream=%v search rows = %d, want 1", stream, got)
			}
		}
	})
}

func TestDeepSeekWebToolsSplice(t *testing.T) {
	f := &fake{t: t, reply: deepSeekWebToolsStream}
	s := newDeepSeekTestServer(t, f, provider.Provider{
		ID: "ds", Preset: "deepseek", Name: "DeepSeek", Key: "k",
		Anthropic:   "http://api.deepseek.com/anthropic",
		Models:      []string{"deepseek-flash", "deepseek-v4-pro"},
		NativeFetch: true,
	})
	const clientTool = `{"name":"get_time","description":"Get time","input_schema":{"type":"object","properties":{}}}`
	const wsTool = `{"type":"web_search_20250305","name":"web_search","max_uses":5}`

	t.Run("swapped preserves output_config intact", func(t *testing.T) {
		setSearchFetch(t, false)
		for _, tc := range []struct {
			name       string
			body       string
			wantEffort string
			wantFormat bool
		}{
			{
				name:       "budget_tokens 8192 (withOutputEffort adds high)",
				body:       `{"model":"ds/deepseek-flash","max_tokens":16384,"stream":true,"thinking":{"type":"enabled","budget_tokens":8192},"tools":[` + wsTool + `],"messages":[{"role":"user","content":"search"}]}`,
				wantEffort: "high",
			},
			{
				name:       "explicit output_config effort max",
				body:       `{"model":"ds/deepseek-flash","max_tokens":16384,"stream":true,"thinking":{"type":"enabled","budget_tokens":8192},"output_config":{"effort":"max"},"tools":[` + wsTool + `],"messages":[{"role":"user","content":"search"}]}`,
				wantEffort: "max",
			},
			{
				name:       "output_config effort with format",
				body:       `{"model":"ds/deepseek-flash","max_tokens":16384,"stream":true,"thinking":{"type":"enabled","budget_tokens":8192},"output_config":{"effort":"high","format":{"type":"json_schema","schema":{"type":"object","properties":{"ok":{"type":"boolean"}}}}},"tools":[` + wsTool + `],"messages":[{"role":"user","content":"search"}]}`,
				wantEffort: "high",
				wantFormat: true,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				f.got = nil
				if code, reply := postTo(t, s, "/v1/messages", tc.body); code != 200 {
					t.Fatalf("status=%d reply=%s", code, reply)
				}
				assertSwappedDeepSeekTools(t, f.got)
				if got := gjson.GetBytes(f.got, "output_config.effort").String(); got != tc.wantEffort {
					t.Fatalf("swapped output_config.effort = %q, want %q (body=%s)", got, tc.wantEffort, f.got)
				}
				if tc.wantFormat && gjson.GetBytes(f.got, "output_config.format.type").String() != "json_schema" {
					t.Fatalf("output_config.format lost: %s", f.got)
				}
				if got := gjson.GetBytes(f.got, "thinking.type").String(); got != "enabled" {
					t.Fatalf("thinking.type = %q, want enabled", got)
				}
			})
		}
	})

	t.Run("unswapped keeps output_config effort intact", func(t *testing.T) {
		setSearchFetch(t, false)
		for _, tc := range []struct {
			name string
			body string
		}{
			{
				name: "v4-pro",
				body: `{"model":"ds/deepseek-v4-pro","max_tokens":16384,"stream":true,"thinking":{"type":"enabled","budget_tokens":8192},"output_config":{"effort":"max"},"tools":[` + wsTool + `],"messages":[{"role":"user","content":"search"}]}`,
			},
			{
				name: "flash with client tool",
				body: `{"model":"ds/deepseek-flash","max_tokens":16384,"stream":true,"thinking":{"type":"enabled","budget_tokens":8192},"output_config":{"effort":"max"},"tools":[` + wsTool + `,` + clientTool + `],"messages":[{"role":"user","content":"search"}]}`,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				f.got = nil
				if code, reply := postTo(t, s, "/v1/messages", tc.body); code != 200 {
					t.Fatalf("status=%d reply=%s", code, reply)
				}
				if got := gjson.GetBytes(f.got, "output_config.effort").String(); got != "max" {
					t.Fatalf("%s unswapped effort = %q, want max (body=%s)", tc.name, got, f.got)
				}
			})
		}
	})

	t.Run("in-place field splice preserves untouched bytes and top-level key order", func(t *testing.T) {
		setSearchFetch(t, false)
		ds := provider.Provider{ID: "ds", Preset: "deepseek", Anthropic: "https://api.deepseek.com/anthropic", NativeFetch: true}
		const rawSystem = `"Keep <b>exact</b> & whitespace  here"`
		const rawOC = `{  "effort": "high"  }`
		const rawMsgs = `[  {"role":"user","content":"check <a href=\"x\">&</a>"}  ]`
		in := []byte(`{"model":"deepseek-flash","system":` + rawSystem + `,"tools":[` + wsTool + `],"thinking":{"type":"enabled","budget_tokens":8192},"output_config":` + rawOC + `,"messages":` + rawMsgs + `}`)
		orig := slices.Clone(in)
		got, swapped := withDeepSeekWebTools(context.Background(), ds, provider.Anthropic, "deepseek-flash", in)
		if !swapped {
			t.Fatalf("expected swap")
		}
		if !bytes.Equal(in, orig) {
			t.Fatalf("input slice mutated in place")
		}
		if !bytes.Contains(got, []byte(`"system":`+rawSystem)) {
			t.Fatalf("system bytes re-encoded: %s", got)
		}
		if !bytes.Contains(got, []byte(`"output_config":`+rawOC)) {
			t.Fatalf("output_config bytes altered: %s", got)
		}
		if !bytes.Contains(got, []byte(`"messages":`+rawMsgs)) {
			t.Fatalf("messages bytes re-encoded: %s", got)
		}
		// Original key order: model -> system -> tools -> thinking -> output_config -> messages (not alphabetical)
		iModel := bytes.Index(got, []byte(`"model"`))
		iSys := bytes.Index(got, []byte(`"system"`))
		iTools := bytes.Index(got, []byte(`"tools"`))
		iThink := bytes.Index(got, []byte(`"thinking"`))
		iOC := bytes.Index(got, []byte(`"output_config"`))
		iMsgs := bytes.Index(got, []byte(`"messages"`))
		if !(iModel >= 0 && iModel < iSys && iSys < iTools && iTools < iThink && iThink < iOC && iOC < iMsgs) {
			t.Fatalf("top-level key order altered (whole body re-encoded?): %s", got)
		}
	})
}

func TestDeepSeekWebToolsAnthropicTranslatedDomainScope(t *testing.T) {
	// readAdvised records allowed_domains / blocked_domains into Request.WebSearchScoped.
	for _, tc := range []struct {
		name       string
		wsTool     string
		wantScoped bool
	}{
		{
			name:       "allowed_domains sets WebSearchScoped",
			wsTool:     `{"type":"web_search_20250305","name":"web_search","max_uses":5,"allowed_domains":["docs.python.org"]}`,
			wantScoped: true,
		},
		{
			name:       "blocked_domains sets WebSearchScoped",
			wsTool:     `{"type":"web_search_20250305","name":"web_search","max_uses":5,"blocked_domains":["bad.example"]}`,
			wantScoped: true,
		},
		{
			name:       "unscoped leaves WebSearchScoped false",
			wsTool:     `{"type":"web_search_20250305","name":"web_search","max_uses":5}`,
			wantScoped: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := parseAnthropic([]byte(`{"model":"deepseek-flash","max_tokens":100,"tools":[` + tc.wsTool + `],"messages":[{"role":"user","content":"hi"}]}`))
			if err != nil {
				t.Fatal(err)
			}
			if !req.WebSearch || req.WebSearchScoped != tc.wantScoped {
				t.Fatalf("WebSearch=%v WebSearchScoped=%v, want true/%v", req.WebSearch, req.WebSearchScoped, tc.wantScoped)
			}
		})
	}

	// An advisor-translated Anthropic turn carries the advisor client tool, so it
	// keeps standard web_search_20250305 even without domain restrictions.
	f := &fake{t: t, reply: deepSeekWebToolsStream}
	s := newDeepSeekTestServer(t, f,
		provider.Provider{
			ID: "ds", Preset: "deepseek", Name: "DeepSeek", Key: "k",
			Anthropic:   "http://api.deepseek.com/anthropic",
			Models:      []string{"deepseek-flash"},
			NativeFetch: true,
		},
		provider.Provider{
			ID: "adv", Name: "Advisor", Key: "k",
			Anthropic: "http://adv.example.com/anthropic",
			Models:    []string{"adv-pro"},
		},
	)
	setSearchFetch(t, false)
	t.Run("advisor translated turn carries advisor client tool so skips swap", func(t *testing.T) {
		f.got = nil
		body := `{"model":"ds/deepseek-flash","max_tokens":16384,"stream":true,"thinking":{"type":"enabled","budget_tokens":8192},"tools":[{"type":"advisor_20260301","name":"advisor","model":"adv/adv-pro"},{"type":"web_search_20250305","name":"web_search","max_uses":5}],"messages":[{"role":"user","content":"search something"}]}`
		if code, reply := postTo(t, s, "/v1/messages", body); code != 200 {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		if bytes.Contains(f.got, []byte("deepseek_web_search")) || bytes.Contains(f.got, []byte("deepseek_read_url")) {
			t.Fatalf("advisor translated turn should not swap: %s", f.got)
		}
		if !bytes.Contains(f.got, []byte("web_search_20250305")) {
			t.Fatalf("advisor translated turn missing web_search_20250305: %s", f.got)
		}
	})
}

func TestDeepSeekWebToolsRefusalFallback(t *testing.T) {
	const wsTool = `{"type":"web_search_20250305","name":"web_search","max_uses":5}`
	const anthBody = `{"model":"ds/deepseek-flash","max_tokens":16384,"stream":true,"thinking":{"type":"enabled","budget_tokens":8192},"output_config":{"effort":"max"},"tools":[` + wsTool + `],"messages":[{"role":"user","content":"search"}]}`

	newStub := func(t *testing.T, handler http.HandlerFunc) *Server {
		t.Helper()
		fresh(t)
		srv := httptest.NewServer(handler)
		t.Cleanup(srv.Close)
		if err := provider.Save(provider.Provider{
			ID: "ds", Preset: "deepseek", Name: "DeepSeek", Key: "k",
			Anthropic:   "http://api.deepseek.com/anthropic",
			Models:      []string{"deepseek-flash"},
			NativeFetch: true,
		}); err != nil {
			t.Fatal(err)
		}
		s := New()
		addr := strings.TrimPrefix(srv.URL, "http://")
		s.client = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		}}}
		setSearchFetch(t, false)
		return s
	}

	for _, tc := range []struct {
		name    string
		errBody string
	}{
		{
			name:    "verbatim client tools thinking mode refusal naming deepseek_web_search",
			errBody: `{"error":{"message":"tools: client tools can only be used together with ` + "`deepseek_web_search`" + ` in thinking mode","type":"invalid_request_error"}}`,
		},
		{
			name:    "verbatim mixed tools refusal naming deepseek_web_search and deepseek_read_url",
			errBody: `{"error":{"message":"tools: other tools cannot be used together with ` + "`deepseek_web_search`" + `, ` + "`deepseek_read_url`" + `, ` + "`safety_check`" + ` or ` + "`title`" + ` yet","type":"invalid_request_error"}}`,
		},
		{
			name:    "verbatim v4-pro unavailable refusal",
			errBody: `{"error":{"message":"The server-side tool calls (deepseek_web_search, deepseek_read_url) and the title generation feature are unavailable for model deepseek-v4-pro. Please use deepseek-flash instead.","type":"invalid_request_error"}}`,
		},
		{
			name:    "mentions deepseek_read_url alone",
			errBody: `{"error":{"message":"The server-side tool call (deepseek_read_url) is unavailable","type":"invalid_request_error"}}`,
		},
	} {
		t.Run("passthrough/"+tc.name, func(t *testing.T) {
			var seen [][]byte
			s := newStub(t, func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				seen = append(seen, b)
				if len(seen) == 1 {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusBadRequest)
					io.WriteString(w, tc.errBody)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, deepSeekWebToolsStream)
			})
			// Request 1: swapped -> 400 -> retries unswapped -> 200.
			if code, reply := postTo(t, s, "/v1/messages", anthBody); code != 200 {
				t.Fatalf("req1 status=%d reply=%s", code, reply)
			}
			if len(seen) != 2 {
				t.Fatalf("req1 upstream calls = %d, want 2", len(seen))
			}
			assertSwappedDeepSeekTools(t, seen[0])
			if bytes.Contains(seen[1], []byte("deepseek_web_search")) || !bytes.Contains(seen[1], []byte("web_search_20250305")) {
				t.Fatalf("retry did not fall back to web_search_20250305: %s", seen[1])
			}
			if got := gjson.GetBytes(seen[1], "output_config.effort").String(); got != "max" {
				t.Fatalf("retry did not restore output_config.effort=max: %s", seen[1])
			}
			// Request 2: remembered unfit -> skips swap immediately (1 upstream call).
			if code, reply := postTo(t, s, "/v1/messages", anthBody); code != 200 {
				t.Fatalf("req2 status=%d reply=%s", code, reply)
			}
			if len(seen) != 3 {
				t.Fatalf("req2 upstream calls = %d total, want 3", len(seen))
			}
			if bytes.Contains(seen[2], []byte("deepseek_web_search")) || !bytes.Contains(seen[2], []byte("web_search_20250305")) {
				t.Fatalf("req2 still swapped after markUnfit: %s", seen[2])
			}
		})
	}

	t.Run("passthrough/unrelated 400 does not retry or markUnfit", func(t *testing.T) {
		var seen [][]byte
		s := newStub(t, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			seen = append(seen, b)
			if len(seen) == 1 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"error":{"message":"max_tokens: exceeds model limit","type":"invalid_request_error"}}`)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, deepSeekWebToolsStream)
		})
		if code, _ := postTo(t, s, "/v1/messages", anthBody); code != 400 {
			t.Fatalf("req1 status=%d, want 400", code)
		}
		if len(seen) != 1 {
			t.Fatalf("unrelated 400 should not retry, got %d calls", len(seen))
		}
		if code, reply := postTo(t, s, "/v1/messages", anthBody); code != 200 {
			t.Fatalf("req2 status=%d reply=%s", code, reply)
		}
		assertSwappedDeepSeekTools(t, seen[1])
	})

	t.Run("passthrough/generic tools: 400 without naming deepseek tools does not retry or markUnfit", func(t *testing.T) {
		var seen [][]byte
		s := newStub(t, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			seen = append(seen, b)
			if len(seen) == 1 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"error":{"message":"tools: bad client schema","type":"invalid_request_error"}}`)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, deepSeekWebToolsStream)
		})
		if code, _ := postTo(t, s, "/v1/messages", anthBody); code != 400 {
			t.Fatalf("req1 status=%d, want 400", code)
		}
		if len(seen) != 1 {
			t.Fatalf("generic tools: 400 should not retry, got %d calls", len(seen))
		}
		if code, reply := postTo(t, s, "/v1/messages", anthBody); code != 200 {
			t.Fatalf("req2 status=%d reply=%s", code, reply)
		}
		assertSwappedDeepSeekTools(t, seen[1])
	})

	t.Run("passthrough/retry also 400 does not poison markUnfit", func(t *testing.T) {
		var seen [][]byte
		s := newStub(t, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			seen = append(seen, b)
			if len(seen) <= 2 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"error":{"message":"tools: client tools can only be used together with `+"`deepseek_web_search`"+` in thinking mode","type":"invalid_request_error"}}`)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, deepSeekWebToolsStream)
		})
		if code, _ := postTo(t, s, "/v1/messages", anthBody); code != 400 {
			t.Fatalf("req1 status=%d, want 400", code)
		}
		if len(seen) != 2 {
			t.Fatalf("req1 upstream calls = %d, want 2", len(seen))
		}
		// Because retry also failed with 400, markUnfit must NOT have been set.
		if code, reply := postTo(t, s, "/v1/messages", anthBody); code != 200 {
			t.Fatalf("req2 status=%d reply=%s", code, reply)
		}
		assertSwappedDeepSeekTools(t, seen[2])
	})

	t.Run("translated/chat generic tools: 400 does not retry or markUnfit", func(t *testing.T) {
		var seen [][]byte
		s := newStub(t, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			seen = append(seen, b)
			if len(seen) == 1 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"error":{"message":"tools: bad client schema","type":"invalid_request_error"}}`)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, deepSeekWebToolsStream)
		})
		chatBody := `{"model":"ds/deepseek-flash","stream":true,"reasoning_effort":"high","web_search_options":{},"messages":[{"role":"user","content":"search"}]}`
		if code, _ := postTo(t, s, "/v1/chat/completions", chatBody); code != 400 {
			t.Fatalf("req1 status=%d, want 400", code)
		}
		if len(seen) != 1 {
			t.Fatalf("translated generic tools: 400 should not retry, got %d calls", len(seen))
		}
		if code, reply := postTo(t, s, "/v1/chat/completions", chatBody); code != 200 {
			t.Fatalf("req2 status=%d reply=%s", code, reply)
		}
		assertSwappedDeepSeekTools(t, seen[1])
	})

	t.Run("translated/chat refusal retries unswapped and remembers unfit", func(t *testing.T) {
		var seen [][]byte
		s := newStub(t, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			seen = append(seen, b)
			if len(seen) == 1 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"error":{"message":"The server-side tool calls (deepseek_web_search, deepseek_read_url) are unavailable","type":"invalid_request_error"}}`)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, deepSeekWebToolsStream)
		})
		chatBody := `{"model":"ds/deepseek-flash","stream":true,"reasoning_effort":"high","web_search_options":{},"messages":[{"role":"user","content":"search"}]}`
		if code, reply := postTo(t, s, "/v1/chat/completions", chatBody); code != 200 {
			t.Fatalf("req1 status=%d reply=%s", code, reply)
		}
		if len(seen) != 2 {
			t.Fatalf("req1 upstream calls = %d, want 2", len(seen))
		}
		assertSwappedDeepSeekTools(t, seen[0])
		if bytes.Contains(seen[1], []byte("deepseek_web_search")) || !bytes.Contains(seen[1], []byte("web_search_20250305")) {
			t.Fatalf("translated retry did not fall back: %s", seen[1])
		}
		if got := gjson.GetBytes(seen[1], "output_config.effort").String(); got != "high" {
			t.Fatalf("translated retry lost output_config.effort=high: %s", seen[1])
		}
		if code, reply := postTo(t, s, "/v1/chat/completions", chatBody); code != 200 {
			t.Fatalf("req2 status=%d reply=%s", code, reply)
		}
		if len(seen) != 3 {
			t.Fatalf("req2 upstream calls = %d total, want 3", len(seen))
		}
		if bytes.Contains(seen[2], []byte("deepseek_web_search")) || !bytes.Contains(seen[2], []byte("web_search_20250305")) {
			t.Fatalf("translated req2 still swapped after markUnfit: %s", seen[2])
		}
	})
}
