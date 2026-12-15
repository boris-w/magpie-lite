package gateway

import (
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

func clientCacheRequest(t *testing.T, fields, messages string) *Request {
	t.Helper()
	r, err := parseAnthropicRequest([]byte(`{"model":"claude-sonnet-5","max_tokens":100,`+fields+`"messages":`+messages+`}`), true)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestClaudeClientCacheTryKeepalive(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		t.Run(fmt.Sprintf("fallback_%t", fallback), func(t *testing.T) {
			w := httptest.NewRecorder()
			alive := &keptAlive{proto: provider.Anthropic}
			if fallback {
				prior := newHoldWriter(w, true)
				prior.alive = alive
				req := clientCacheRequest(t, `"tools":[{"name":"read","input_schema":{"type":"object"},"cache_control":{"type":"ephemeral"}}],`, `[{"role":"user","content":"hi"}]`)
				cacheReportTry(prior, req)
				prior.keepAlive()
				if w.Flushed {
					t.Fatal("Claude selection did not hold keepalives")
				}
				// A failed try can leave a note on the shared writer before
				// headers go out. The next candidate must remove it too.
				w.Header().Set("X-Magpie-Cache-Marks-Dropped", "tools:1")
			}
			hw := newHoldWriter(w, true)
			hw.alive = alive
			cacheReportTry(hw, nil)
			hw.keepAlive()
			if !w.Flushed || w.Body.String() != ": keepalive\n" {
				t.Fatalf("API-key keepalive held for Claude selection: %q", w.Body.String())
			}
			if got := w.Result().Header.Get("X-Magpie-Cache-Marks-Dropped"); got != "" {
				t.Fatalf("API-key keepalive leaked a Claude report: %q", got)
			}
		})
	}
}
