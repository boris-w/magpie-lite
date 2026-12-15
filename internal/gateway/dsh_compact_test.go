package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// dshUA is DSH 0.2.2's User-Agent (llm's attributionHeaders), which its
// llm-pi-ai routes, magpie's among them, send with nothing else of its own.
const dshUA = "deepseek-harness/0.2.2-rc.1 (+https://github.com/deepseek-ai/deepseek-harness)"

// dshCompactAsk is the first line of compaction-basic's
// COMPACTION_INSTRUCTION (@deepseek-ai/dsh-compaction-basic 0.0.1-rc.3),
// the user message DSH puts after the conversation it compacts.
const dshCompactAsk = "You are now acting as a compaction engine for this AI coding assistant. Condense the conversation ABOVE into a structured checkpoint that lets another model resume the work with no loss of essential context.\n\nOutput EXACTLY the Markdown structure below: keep every section, in order."

// dshSetup is a provider serving m1, m2 and m3 on a fake Anthropic
// upstream that notes the model of the last request, and streams its
// reply when asked to: the gateway streams a translated request.
func dshSetup(t *testing.T) *desktopSubagentUpstream {
	t.Helper()
	fresh(t)
	return fakeServing(t)
}

// fakeServing is dshSetup's provider in whatever home the test has set up.
func fakeServing(t *testing.T) *desktopSubagentUpstream {
	t.Helper()
	noRests()
	t.Cleanup(noRests)
	u := &desktopSubagentUpstream{}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		model := modelOf(body)
		u.mu.Lock()
		u.model, u.path = model, r.URL.Path
		u.mu.Unlock()
		var in struct{ Stream bool }
		json.Unmarshal(body, &in)
		if !in.Stream {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"id":"reply","type":"message","role":"assistant","model":"`+model+`","content":[{"type":"text","text":"on it"}],"stop_reason":"end_turn","usage":{"input_tokens":7,"output_tokens":1}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, e := range []string{
			`event: message_start` + "\n" + `data: {"type":"message_start","message":{"id":"reply","type":"message","role":"assistant","model":"` + model + `","content":[],"usage":{"input_tokens":7,"output_tokens":0}}}`,
			`event: content_block_start` + "\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`event: content_block_delta` + "\n" + `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"on it"}}`,
			`event: content_block_stop` + "\n" + `data: {"type":"content_block_stop","index":0}`,
			`event: message_delta` + "\n" + `data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`,
			`event: message_stop` + "\n" + `data: {"type":"message_stop"}`,
		} {
			io.WriteString(w, e+"\n\n")
		}
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "fake", Name: "Fake", Key: "k", Anthropic: up.URL, Models: []string{"m1", "m2", "m3"}}); err != nil {
		t.Fatal(err)
	}
	return u
}
