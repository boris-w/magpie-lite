package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// deepseekBodyCap is what DeepSeek's API answered a Codex user's long
// session with (celestial_eagle_99230 on Discord: "1017dp: 413 Request
// Entity Too Large: Failed to buffer the request body: length limit
// exceeded"): axum's text for a body past its byte limit, as text/plain.
// It is a cap on the request's bytes, which DeepSeek documents nowhere;
// its 1M-token window is not what was full.
const deepseekBodyCap = "Failed to buffer the request body: length limit exceeded"

// deepseekOverflow is DeepSeek's own 400 for a prompt past the model's
// window, OpenAI's words.
const deepseekOverflow = `{"error":{"message":"This model's maximum context length is 1048576 tokens. However, you requested 1100000 tokens (1100000 in the messages, 0 in the completion). Please reduce the length of the messages or completion.","type":"invalid_request_error","param":null,"code":"invalid_request_error"}}`

// capped is an upstream that refuses a body of more than most bytes with
// status and body (as ctype), and answers any other with a summary in its
// protocol's stream. Every body it is sent is kept.
type capped struct {
	proto  provider.Protocol
	most   int
	status int
	ctype  string
	body   string
	mu     sync.Mutex
	got    [][]byte
}

func (c *capped) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	c.mu.Lock()
	c.got = append(c.got, b)
	c.mu.Unlock()
	if len(b) > c.most {
		w.Header().Set("Content-Type", c.ctype)
		w.WriteHeader(c.status)
		io.WriteString(w, c.body)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	if c.proto == provider.Chat {
		io.WriteString(w, sse(
			`data: {"id":"c1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"SUMMARY"}}]}`,
			`data: {"id":"c1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":1}}`,
			`data: [DONE]`))
		return
	}
	io.WriteString(w, sse(
		`data: {"type":"response.output_item.done","output_index":0,"item":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"SUMMARY"}]}}`,
		`data: {"type":"response.completed","response":{"id":"resp_s","status":"completed","output":[]}}`))
}

func (c *capped) calls() [][]byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([][]byte(nil), c.got...)
}

// cappedOn saves provider "fake" (model m1) on c, as setup does.
func cappedOn(t *testing.T, c *capped) {
	t.Helper()
	noRests()
	t.Cleanup(noRests)
	// The hold before routing is not what these tests are about, and their
	// bodies are up to 42 MB: magpie's work on one before its first route
	// is ~0.6s, ~9s under -race on a loaded Mac, and past unroutedUnknown's
	// 30s on a loaded ubuntu runner under -race, which answered the
	// compaction 504 "held 30s without routing" (#5571). The hold's own
	// tests are in unrouted_test.go.
	unknownLimit(t, 10*time.Minute)
	unroutedLimits(t, unroutedShow, 10*time.Minute)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	up := httptest.NewServer(c)
	t.Cleanup(up.Close)
	p := provider.Provider{ID: "fake", Name: "1017dp", Key: "k", Models: []string{"m1"}}
	if c.proto == provider.Chat {
		p.Chat = up.URL + "/v1"
	} else {
		p.Responses = up.URL + "/v1"
	}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
}

// The turn itself, refused with DeepSeek's byte cap before Codex's stream
// began, reaches Codex as response.failed context_length_exceeded, the
// code it compacts on; another client keeps the 413.
func TestDeepSeekByteCapTurn(t *testing.T) {
	for _, proto := range []provider.Protocol{provider.Chat, provider.Responses} {
		t.Run(string(proto), func(t *testing.T) {
			fresh(t)
			up := &capped{proto: proto, most: 0, status: 413, ctype: "text/plain; charset=utf-8", body: deepseekBodyCap}
			cappedOn(t, up)
			code, ctype, body := askCodexStream(t, New(), "fake/m1", codexUA, nil)
			if code != 200 || !strings.HasPrefix(ctype, "text/event-stream") || failedCode(body) != "context_length_exceeded" {
				t.Fatalf("Codex wasn't told to compact: %d %s %s", code, ctype, body)
			}
			code, _, body = askCodexStream(t, New(), "fake/m1", "opencode/1.4.0 ai-sdk/openai", nil)
			if code != 413 || !strings.Contains(body, "request_too_large") {
				t.Fatalf("another client's 413: %d %s", code, body)
			}
		})
	}
}
