package gateway

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/budget"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/usage"
)

func newDeepSeekFetchServer(t *testing.T, handler http.HandlerFunc, ps ...provider.Provider) *Server {
	t.Helper()
	fresh(t)
	up := httptest.NewServer(handler)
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

func dsPresetProvider(nativeFetch bool) provider.Provider {
	return provider.Provider{
		ID:          "ds",
		Preset:      "deepseek",
		Name:        "DeepSeek",
		Key:         "sk-ds-secret-1234",
		KeyName:     "DS Primary",
		Chat:        "http://api.deepseek.com/v1",
		Responses:   "http://api.deepseek.com/v1",
		Anthropic:   "http://api.deepseek.com/anthropic",
		Models:      []string{"deepseek-flash", "deepseek-v4-pro"},
		NativeFetch: nativeFetch,
	}
}

func TestDeepSeekFetchPaginationAndBudget(t *testing.T) {
	t.Run("offset and max_chars paginate DeepSeek Fetch API markdown", func(t *testing.T) {
		round1SSE := sse(
			`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_pg1","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":50,"output_tokens":1}}}`,
			`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_pg1","name":"web_fetch","input":{"url":"http://docs.example/long","offset":10,"max_chars":20}}}`,
			`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
			`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":10}}`,
			`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
		)
		round2SSE := sse(
			`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_pg2","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":80,"output_tokens":1}}}`,
			`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Paginated ok."}}`,
			`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
			`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":8}}`,
			`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
		)

		var mu sync.Mutex
		var modelBodies [][]byte
		s := newDeepSeekFetchServer(t, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			if r.URL.Path == "/v1/tools/fetch" {
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, `{"title":"Long","content":"0123456789ABCDEFGHIJKLMNOPQRSTabcdefghij"}`)
				return
			}
			modelBodies = append(modelBodies, b)
			step := len(modelBodies)
			mu.Unlock()
			w.Header().Set("Content-Type", "text/event-stream")
			if step == 1 {
				io.WriteString(w, round1SSE)
				return
			}
			io.WriteString(w, round2SSE)
		}, dsPresetProvider(true))
		publicNames(t)

		body := `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,"thinking":{"type":"disabled"},"tools":[{"type":"web_search_20250305","name":"web_search"}],"messages":[{"role":"user","content":"read chunk"}]}`
		code, reply := postTo(t, s, "/v1/messages", body)
		if code != 200 || !strings.Contains(reply, "Paginated ok.") {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		if len(modelBodies) != 2 {
			t.Fatalf("rounds = %d, want 2", len(modelBodies))
		}
		r2 := string(modelBodies[1])
		if !strings.Contains(r2, "ABCDEFGHIJKLMNOPQRST") || !strings.Contains(r2, "10 more characters: call web_fetch with offset=30") {
			t.Fatalf("round 2 missing expected paginated chunk: %s", r2)
		}
	})

	t.Run("over-budget caller key gets neutral refusal without hitting DeepSeek Fetch API", func(t *testing.T) {
		round1SSE := sse(
			`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_b1","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":450,"output_tokens":1}}}`,
			`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_b1","name":"web_fetch","input":{"url":"http://docs.example/over"}}}`,
			`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
			`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":100}}`,
			`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
		)
		round2SSE := sse(
			`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_b2","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":500,"output_tokens":1}}}`,
			`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Budget handled."}}`,
			`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
			`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":8}}`,
			`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
		)

		var mu sync.Mutex
		var modelBodies [][]byte
		var fetchHits int
		var keys []access.Key
		var secrets []string
		s := newDeepSeekFetchServer(t, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			if r.URL.Path == "/v1/tools/fetch" {
				fetchHits++
				mu.Unlock()
				w.WriteHeader(200)
				io.WriteString(w, `{"title":"No","content":"SHOULD_NOT_FETCH"}`)
				return
			}
			modelBodies = append(modelBodies, b)
			step := len(modelBodies)
			mu.Unlock()
			if step == 1 {
				// Spend the caller key's whole budget before the fetch tool runs.
				recordCallerSpend(t, keys[0].ID, 600)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			if step == 1 {
				io.WriteString(w, round1SSE)
				return
			}
			io.WriteString(w, round2SSE)
		}, dsPresetProvider(true))
		budget.Forget()
		t.Cleanup(budget.Forget)
		publicNames(t)
		keys, secrets = newCaller(t, "CappedDS")
		setLimit(t, keys[0].ID, &access.Limit{Period: "total", Tokens: 500})

		body := `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,"thinking":{"type":"disabled"},"tools":[{"type":"web_search_20250305","name":"web_search"}],"messages":[{"role":"user","content":"fetch over budget"}]}`
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+secrets[0])
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Budget handled.") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if fetchHits != 0 {
			t.Fatalf("over-budget fetch hit DeepSeek Fetch API (%d times)", fetchHits)
		}
		r2 := string(modelBodies[1])
		if !strings.Contains(r2, "web_fetch isn't available for this turn.") {
			t.Fatalf("round 2 missing neutral refusal: %s", r2)
		}
		if strings.Contains(r2, "CappedDS") || strings.Contains(strings.ToLower(r2), "magpie") {
			t.Fatalf("round 2 leaked key name or magpie: %s", r2)
		}
	})

	t.Run("turning NativeFetch off mid-turn refuses web_fetch without calling DeepSeek Fetch API", func(t *testing.T) {
		round1SSE := sse(
			`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_m1","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":50,"output_tokens":1}}}`,
			`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_m1","name":"web_fetch","input":{"url":"http://docs.example/mid"}}}`,
			`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
			`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":10}}`,
			`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
		)
		round2SSE := sse(
			`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_m2","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":80,"output_tokens":1}}}`,
			`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Disabled mid-turn."}}`,
			`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
			`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":8}}`,
			`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
		)

		var mu sync.Mutex
		var modelBodies [][]byte
		var fetchHits int
		s := newDeepSeekFetchServer(t, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			if r.URL.Path == "/v1/tools/fetch" {
				fetchHits++
				mu.Unlock()
				w.WriteHeader(200)
				io.WriteString(w, `{"title":"No","content":"SHOULD_NOT_FETCH"}`)
				return
			}
			modelBodies = append(modelBodies, b)
			step := len(modelBodies)
			mu.Unlock()
			if step == 1 {
				setDeepSeekNativeFetch(t, "ds", false)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			if step == 1 {
				io.WriteString(w, round1SSE)
				return
			}
			io.WriteString(w, round2SSE)
		}, dsPresetProvider(true))
		publicNames(t)

		body := `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,"thinking":{"type":"disabled"},"tools":[{"type":"web_search_20250305","name":"web_search"}],"messages":[{"role":"user","content":"fetch mid-turn"}]}`
		code, reply := postTo(t, s, "/v1/messages", body)
		if code != 200 || !strings.Contains(reply, "Disabled mid-turn.") {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		if fetchHits != 0 {
			t.Fatalf("mid-turn disabled fetch hit DeepSeek Fetch API (%d times)", fetchHits)
		}
		if len(modelBodies) != 2 || !strings.Contains(string(modelBodies[1]), "web_fetch isn't available for this turn.") {
			t.Fatalf("round 2 missing neutral refusal: %s", string(modelBodies[1]))
		}
	})
}

func recordCallerSpend(t *testing.T, keyID string, tokens int) {
	t.Helper()
	budget.Append(usage.Record{Time: limitClock(), CallerKeyID: keyID, Input: tokens})
}

func TestDeepSeekFetchEligibilityAndSwitchIndependence(t *testing.T) {
	const wsTool = `{"type":"web_search_20250305","name":"web_search","max_uses":5}`
	const clientTool = `{"name":"get_time","description":"Get time","input_schema":{"type":"object","properties":{}}}`
	const fetchClientTool = `{"name":"fetch_url","description":"Fetch","input_schema":{"type":"object","properties":{"url":{"type":"string"}}}}`
	const thinkOn = `"thinking":{"type":"enabled","budget_tokens":4096}`

	t.Run("NativeFetch off with global SearchFetch on stays plain web_search (no swap, no web_fetch)", func(t *testing.T) {
		f := &fake{t: t, reply: deepSeekWebToolsStream}
		s := newDeepSeekTestServer(t, f, dsPresetProvider(false))
		setSearchFetch(t, true)
		for _, body := range []string{
			// No client tools, thinking on: would have swapped under old SearchFetch-gated code.
			`{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `],"messages":[{"role":"user","content":"hi"}]}`,
			// With client tools, thinking on: must NOT add web_fetch.
			`{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `,` + clientTool + `],"messages":[{"role":"user","content":"hi"}]}`,
			// Thinking off, no client tools: must NOT add web_fetch.
			`{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,"thinking":{"type":"disabled"},"tools":[` + wsTool + `],"messages":[{"role":"user","content":"hi"}]}`,
		} {
			f.got = nil
			code, reply := postTo(t, s, "/v1/messages", body)
			if code != 200 {
				t.Fatalf("status=%d reply=%s", code, reply)
			}
			toolsRaw := gjson.GetBytes(f.got, "tools").Raw
			if strings.Contains(toolsRaw, "deepseek_web_search") || strings.Contains(toolsRaw, "web_fetch") {
				t.Fatalf("NativeFetch=false must not swap or add web_fetch (even with SearchFetch=true): %s", toolsRaw)
			}
			if !strings.Contains(toolsRaw, "web_search_20250305") {
				t.Fatalf("lost web_search_20250305: %s", toolsRaw)
			}
		}
	})

	t.Run("NativeFetch on with global SearchFetch off swaps client-tool-free thinking turns and adds web_fetch otherwise", func(t *testing.T) {
		f := &fake{t: t, reply: deepSeekWebToolsStream}
		s := newDeepSeekTestServer(t, f, dsPresetProvider(true))
		setSearchFetch(t, false)

		// 1) No client tools + thinking on -> swaps to native DeepSeek web tools, does NOT add web_fetch.
		f.got = nil
		code, reply := postTo(t, s, "/v1/messages",
			`{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,`+thinkOn+`,"tools":[`+wsTool+`],"messages":[{"role":"user","content":"hi"}]}`)
		if code != 200 {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		assertSwappedDeepSeekTools(t, f.got)
		if strings.Contains(gjson.GetBytes(f.got, "tools").Raw, `"name":"web_fetch"`) {
			t.Fatalf("native-swapped turn must not also add web_fetch: %s", f.got)
		}

		// 2) With client tool + thinking on -> keeps web_search_20250305 AND adds web_fetch.
		f.got = nil
		code, reply = postTo(t, s, "/v1/messages",
			`{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,`+thinkOn+`,"tools":[`+wsTool+`,`+clientTool+`],"messages":[{"role":"user","content":"hi"}]}`)
		if code != 200 {
			t.Fatalf("status=%d reply=%s", code, reply)
		}
		toolsRaw := gjson.GetBytes(f.got, "tools").Raw
		if !strings.Contains(toolsRaw, `"type":"web_search_20250305"`) || !strings.Contains(toolsRaw, `"name":"web_fetch"`) || !strings.Contains(toolsRaw, `"name":"get_time"`) {
			t.Fatalf("expected web_search_20250305 + web_fetch + get_time, got: %s", toolsRaw)
		}
		if strings.Contains(toolsRaw, "deepseek_web_search") {
			t.Fatalf("client-tool turn must not swap to deepseek_web_search: %s", toolsRaw)
		}
	})

	t.Run("ineligible turns with NativeFetch on never add web_fetch", func(t *testing.T) {
		f := &fake{t: t, reply: deepSeekWebToolsStream}
		relay := provider.Provider{
			ID: "relay", Preset: "deepseek", Name: "Relay", Key: "k", Searches: true, NativeFetch: true,
			Anthropic: "http://relay.example.com/anthropic", Models: []string{"deepseek-flash"},
		}
		s := newDeepSeekTestServer(t, f, dsPresetProvider(true), relay)
		setSearchFetch(t, false)

		for _, tc := range []struct {
			name string
			ctx  context.Context
			body string
		}{
			{
				name: "client brings fetch_url",
				body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `,` + fetchClientTool + `],"messages":[{"role":"user","content":"hi"}]}`,
			},
			{
				name: "client brings deferred WebFetch",
				body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `],"messages":[{"role":"user","content":[{"type":"tool_addition","tool":{"type":"tool_definition","definition":{"name":"WebFetch","description":"Fetch","input_schema":{"type":"object"}}}},{"type":"text","text":"hi"}]}]}`,
			},
			{
				name: "deepseek-v4-pro",
				body: `{"model":"ds/deepseek-v4-pro","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `,` + clientTool + `],"messages":[{"role":"user","content":"hi"}]}`,
			},
			{
				name: "non-DeepSeek host",
				body: `{"model":"relay/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `,` + clientTool + `],"messages":[{"role":"user","content":"hi"}]}`,
			},
			{
				name: "searching sub-request",
				ctx:  context.WithValue(context.Background(), searchingKey{}, true),
				body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[` + wsTool + `,` + clientTool + `],"messages":[{"role":"user","content":"hi"}]}`,
			},
			{
				name: "tool_choice none",
				body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tool_choice":{"type":"none"},"tools":[` + wsTool + `,` + clientTool + `],"messages":[{"role":"user","content":"hi"}]}`,
			},
			{
				name: "allowed_domains set",
				body: `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,` + thinkOn + `,"tools":[{"type":"web_search_20250305","name":"web_search","allowed_domains":["docs.python.org"]},` + clientTool + `],"messages":[{"role":"user","content":"hi"}]}`,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ctx := tc.ctx
				if ctx == nil {
					ctx = context.Background()
				}
				f.got = nil
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(tc.body)).WithContext(ctx)
				req.Header.Set("Content-Type", "application/json")
				s.Handler().ServeHTTP(rec, req)
				if rec.Code != 200 {
					t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
				}
				toolsRaw := gjson.GetBytes(f.got, "tools").Raw
				if strings.Contains(toolsRaw, `"name":"web_fetch"`) || strings.Contains(toolsRaw, `"name":"web_fetch_2"`) || strings.Contains(toolsRaw, `"name":"magpie_web_fetch"`) {
					t.Fatalf("%s unexpectedly added web_fetch: %s", tc.name, toolsRaw)
				}
			})
		}
	})
}

func TestDeepSeekFetchClientToolTurnAndContinuation(t *testing.T) {
	// Turn 1: model calls client tool get_time -> ends with tool_use to client.
	// Turn 2: client returns tool_result for get_time -> model calls web_fetch -> final text.
	turn1SSE := sse(
		`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_ct1","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":50,"output_tokens":1}}}`,
		`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_gt1","name":"get_time","input":{}}}`,
		`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
		`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":10}}`,
		`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
	)
	turn2Round1SSE := sse(
		`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_ct2a","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":90,"output_tokens":1}}}`,
		`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_wf2","name":"web_fetch","input":{"url":"http://docs.example/news"}}}`,
		`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
		`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":10}}`,
		`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
	)
	turn2Round2SSE := sse(
		`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_ct2b","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":130,"output_tokens":1}}}`,
		`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":"At 12:00, the headline was Hello."}}`,
		`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
		`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":12}}`,
		`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
	)

	var mu sync.Mutex
	var step int
	var fetchHits int
	s := newDeepSeekFetchServer(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		mu.Lock()
		if r.URL.Path == "/v1/tools/fetch" {
			fetchHits++
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"title":"News","content":"Headline: Hello."}`)
			return
		}
		step++
		cur := step
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		switch cur {
		case 1:
			io.WriteString(w, turn1SSE)
		case 2:
			io.WriteString(w, turn2Round1SSE)
		default:
			io.WriteString(w, turn2Round2SSE)
		}
	}, dsPresetProvider(true))
	publicNames(t)

	const tools = `[{"type":"web_search_20250305","name":"web_search"},{"name":"get_time","description":"Get time","input_schema":{"type":"object","properties":{}}}]`
	code, reply1 := postTo(t, s, "/v1/messages",
		`{"model":"ds/deepseek-flash","max_tokens":4096,"stream":false,"thinking":{"type":"enabled","budget_tokens":4096},"tools":`+tools+`,"messages":[{"role":"user","content":"What time is it and check news?"}]}`)
	if code != 200 {
		t.Fatalf("turn 1 status=%d reply=%s", code, reply1)
	}
	if gjson.Get(reply1, "stop_reason").String() != "tool_use" || gjson.Get(reply1, "content.0.name").String() != "get_time" {
		t.Fatalf("turn 1 should end with client tool_use get_time: %s", reply1)
	}

	// Turn 2: client returns tool_result for get_time.
	code, reply2 := postTo(t, s, "/v1/messages",
		`{"model":"ds/deepseek-flash","max_tokens":4096,"stream":false,"thinking":{"type":"enabled","budget_tokens":4096},"tools":`+tools+`,"messages":[`+
			`{"role":"user","content":"What time is it and check news?"},`+
			`{"role":"assistant","content":[{"type":"tool_use","id":"toolu_gt1","name":"get_time","input":{}}]},`+
			`{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_gt1","content":"12:00"}]}]}`)
	if code != 200 || !strings.Contains(reply2, "At 12:00, the headline was Hello.") {
		t.Fatalf("turn 2 status=%d reply=%s", code, reply2)
	}
	if fetchHits != 1 {
		t.Fatalf("turn 2 fetch API hits = %d, want 1", fetchHits)
	}
}

func TestDeepSeekFetchHistoryWithPriorNativeBlocks(t *testing.T) {
	// Turn 1 used native DeepSeek web tools (no client tools); Turn 2 adds a client
	// tool so it leaves relay and offers web_search_20250305 + web_fetch + get_time.
	// History carries Turn 1's native server blocks (deepseek_web_search,
	// deepseek_read_url, web_search_tool_result, web_fetch_tool_result with signature)
	// plus a magpie fetch card and a Kelivo-replayed srvtoolu_ pair.
	var gotBody []byte
	s := newDeepSeekFetchServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, sse(
			`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_h2","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":50,"output_tokens":1}}}`,
			`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Follow-up ok."}}`,
			`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
			`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":5}}`,
			`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
		))
	}, dsPresetProvider(true))

	body := `{"model":"ds/deepseek-flash","max_tokens":4096,"stream":true,"thinking":{"type":"enabled","budget_tokens":4096},` +
		`"tools":[{"type":"web_search_20250305","name":"web_search"},{"name":"get_time","description":"time","input_schema":{"type":"object","properties":{}}}],` +
		`"messages":[` +
		`{"role":"user","content":"Check DeepSeek docs"},` +
		`{"role":"assistant","content":[` +
		`{"type":"thinking","thinking":"Checking","signature":"SIG_T1"},` +
		`{"type":"server_tool_use","id":"srvtoolu_ds_01","name":"deepseek_web_search","input":{"action":"search","queries":["deepseek"]},"kind":"deep_search"},` +
		`{"type":"web_search_tool_result","tool_use_id":"srvtoolu_ds_01","content":[{"type":"web_search_result","title":"Docs","url":"https://api-docs.deepseek.com","encrypted_content":"ENC_T1"}]},` +
		`{"type":"server_tool_use","id":"srvtoolu_rl_01","name":"deepseek_read_url","input":{"action":"read_link","url":"https://api-docs.deepseek.com"},"kind":"read_link"},` +
		`{"type":"web_fetch_tool_result","tool_use_id":"srvtoolu_rl_01","content":{"type":"web_fetch_result","url":"https://api-docs.deepseek.com","content":{"type":"document","source":{"type":"text","media_type":"text/plain","data":""},"title":"Docs"}},"signature":"SEALED_T1_PAGE"},` +
		`{"type":"server_tool_use","id":"srvtoolu_magpiefetch_00112233445566778899aabb","name":"web_fetch","input":{"url":"https://drop.example"}},` +
		`{"type":"web_fetch_tool_result","tool_use_id":"srvtoolu_magpiefetch_00112233445566778899aabb","content":{"type":"web_fetch_result","url":"https://drop.example","content":{"type":"document","source":{"type":"text","media_type":"text/plain","data":"DROP_ME"}}}},` +
		`{"type":"tool_use","id":"srvtoolu_ds_replayed","name":"search_web","input":{}},` +
		`{"type":"text","text":"Turn 1 answer."}]},` +
		`{"role":"user","content":[{"type":"tool_result","tool_use_id":"srvtoolu_ds_replayed","content":"REPLAYED_DROP"}]},` +
		`{"role":"user","content":"Now follow up with tools."}]}`

	code, reply := postTo(t, s, "/v1/messages", body)
	if code != 200 || !strings.Contains(reply, "Follow-up ok.") {
		t.Fatalf("status=%d reply=%s", code, reply)
	}
	toolsRaw := gjson.GetBytes(gotBody, "tools").Raw
	if !strings.Contains(toolsRaw, `"type":"web_search_20250305"`) || !strings.Contains(toolsRaw, `"name":"web_fetch"`) || !strings.Contains(toolsRaw, `"name":"get_time"`) {
		t.Fatalf("unexpected tools: %s", toolsRaw)
	}
	msgsRaw := gjson.GetBytes(gotBody, "messages").Raw
	// Native DeepSeek server blocks from Turn 1 must be preserved verbatim.
	for _, want := range []string{
		`"id":"srvtoolu_ds_01"`, `"name":"deepseek_web_search"`,
		`"tool_use_id":"srvtoolu_ds_01"`, `"encrypted_content":"ENC_T1"`,
		`"id":"srvtoolu_rl_01"`, `"name":"deepseek_read_url"`,
		`"tool_use_id":"srvtoolu_rl_01"`, `"signature":"SEALED_T1_PAGE"`,
		`"signature":"SIG_T1"`, "Turn 1 answer.", "Now follow up with tools.",
	} {
		if !strings.Contains(msgsRaw, want) {
			t.Fatalf("history lost native DeepSeek block fragment %s:\n%s", want, msgsRaw)
		}
	}
	// Magpie fetch card and Kelivo replayed srvtoolu_ client call must be stripped.
	for _, bad := range []string{
		"srvtoolu_magpiefetch_", "DROP_ME", "srvtoolu_ds_replayed", "REPLAYED_DROP",
	} {
		if bytes.Contains(gotBody, []byte(bad)) {
			t.Fatalf("history leaked stripped card fragment %q:\n%s", bad, gotBody)
		}
	}
}

func TestTranslateWebSearchProtocolUnchangedForNonDeepSeek(t *testing.T) {
	// A non-DeepSeek provider that searches on both Responses and Anthropic
	// (with usable() ordering Responses before Anthropic) must keep pre-change
	// translate() selection: when an Anthropic request with web_search leaves
	// relay (e.g. for advisor), translate() still picks the first self-searching
	// protocol in usable() (Responses), rather than staying on Anthropic.
	var gotPath string
	s := newDeepSeekFetchServer(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.HasSuffix(r.URL.Path, "/responses") {
			io.WriteString(w, sse(
				`event: response.created`+"\n"+`data: {"type":"response.created","response":{"id":"resp_1","model":"m1"}}`,
				`event: response.output_text.delta`+"\n"+`data: {"type":"response.output_text.delta","delta":"ok"}`,
				`event: response.completed`+"\n"+`data: {"type":"response.completed","response":{"id":"resp_1","model":"m1","status":"completed","usage":{"input_tokens":10,"output_tokens":2}}}`,
			))
			return
		}
		io.WriteString(w, sse(
			`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m1","content":[],"usage":{"input_tokens":10,"output_tokens":1}}}`,
			`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":"ok"}}`,
			`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
			`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}`,
			`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
		))
	},
		provider.Provider{
			ID: "relay", Name: "Relay", Key: "k", Searches: true,
			Responses: "http://relay.example/v1",
			Anthropic: "http://relay.example/anthropic",
			Models:    []string{"m1"},
		},
		provider.Provider{
			ID: "adv", Name: "Advisor", Key: "k",
			Anthropic: "http://adv.example/anthropic",
			Models:    []string{"adv-pro"},
		},
	)

	body := `{"model":"relay/m1","max_tokens":1024,"stream":true,"tools":[{"type":"advisor_20260301","name":"advisor","model":"adv/adv-pro"},{"type":"web_search_20250305","name":"web_search","max_uses":5}],"messages":[{"role":"user","content":"search something"}]}`
	code, reply := postTo(t, s, "/v1/messages", body)
	if code != 200 {
		t.Fatalf("status=%d reply=%s", code, reply)
	}
	if gotPath != "/v1/responses" {
		t.Fatalf("non-DeepSeek translate() picked upstream path %q, want /v1/responses (first self-searching API in usable)", gotPath)
	}
}
