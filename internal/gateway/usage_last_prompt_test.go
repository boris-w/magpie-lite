package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/usage"
)

// A reply that more than one upstream request answered tells its client
// the last request's prompt (input, cache writes, cache reads): Claude
// Code reads the last reply's three as how full its conversation is, and
// each later request re-sent what the earlier one had. Summed, a reply
// after a ToolSearch read 1,154,857 cached tokens for a ~577k
// conversation and Claude Code compacted early (sleepy_shibe on
// Discord). Each request is still billed (Deferred, billed).

// anthUsageOf is what an Anthropic stream's client takes as the reply's
// usage: message_start's, each message_delta's counts laid over it.
func anthUsageOf(t *testing.T, raw string) map[string]float64 {
	t.Helper()
	out := map[string]float64{}
	for _, l := range strings.Split(raw, "\n") {
		data, ok := strings.CutPrefix(l, "data: ")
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
		u := ev.Usage
		if ev.Type == "message_start" {
			u = ev.Message.Usage
		}
		for k, v := range u {
			if n, ok := v.(float64); ok {
				out[k] = n
			}
		}
	}
	return out
}

func wantPrompt(t *testing.T, got map[string]float64, input, write, read float64) {
	t.Helper()
	if got["input_tokens"] != input || got["cache_creation_input_tokens"] != write || got["cache_read_input_tokens"] != read {
		t.Errorf("client told input %v, cache writes %v, cache reads %v; want the last request's %v, %v, %v",
			got["input_tokens"], got["cache_creation_input_tokens"], got["cache_read_input_tokens"], input, write, read)
	}
}

// The translated route's tries (#5115): Gemini answering with only its
// reasoning, asked again three times, and a cut reply's continuation.
func TestRetriedReplyTellsLastPrompt(t *testing.T) {
	gem := func(text string, thought bool) string {
		return fmt.Sprintf(`data: {"candidates":[{"content":{"role":"model","parts":[{"text":%q,"thought":%t}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":500000,"cachedContentTokenCount":380000,"candidatesTokenCount":10}}`+"\n\n", text, thought)
	}
	for _, a := range []struct{ name, path, body string }{
		{"chat", "/v1/chat/completions", `{"model":"gem/gemini-3.8-flash","stream":true,"messages":[{"role":"user","content":"hi"}]}`},
		{"anthropic", "/v1/messages", `{"model":"gem/gemini-3.8-flash","stream":true,"max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`},
	} {
		t.Run(a.name, func(t *testing.T) {
			fresh(t)
			calls := 0
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.ReadAll(r.Body)
				calls++
				w.Header().Set("Content-Type", "text/event-stream")
				if calls <= 3 {
					io.WriteString(w, gem("Let me see.", true))
					return
				}
				io.WriteString(w, gem("hello", false))
			}))
			t.Cleanup(up.Close)
			saveGem(t, up.URL, "gemini-3.8-flash")
			code, body := post(t, a.path, a.body)
			if code != 200 || calls != 4 || !strings.Contains(body, "hello") {
				t.Fatalf("not asked past three empty replies: %d calls, %d %s", calls, code, body)
			}
			if a.name == "chat" {
				if u := chatUsageOf(body); u["prompt_tokens"] != 500000.0 {
					t.Errorf("client prompt_tokens %v, want the last try's 500000, not the four tries' sum", u["prompt_tokens"])
				}
			} else {
				wantPrompt(t, anthUsageOf(t, body), 120000, 0, 380000)
			}
			records := usage.Load(time.Time{})
			if len(records) != 1 || records[0].Input != 4*120000 || records[0].CacheRead != 4*380000 {
				t.Errorf("ledger %+v, want each of the four tries billed", records)
			}
		})
	}
}
