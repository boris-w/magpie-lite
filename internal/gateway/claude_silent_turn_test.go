package gateway

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// A reply whose events end with neither its stop nor an error — a run
// ended by magpie (its timeout) with nothing said, or cut part way — is
// a failure, not a finished reply of nothing, streamed or not.
func TestRelayUnendedReplyFails(t *testing.T) {
	for _, said := range []string{"", "half an ans"} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("said=%q/stream=%v", said, stream), func(t *testing.T) {
				events := make(chan Event, 4)
				events <- Event{Kind: KStart, Model: "claude-sonnet-5-5"}
				if said != "" {
					events <- Event{Kind: KText, Text: said}
				}
				close(events)
				rec := httptest.NewRecorder()
				r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
				var u Usage
				var ok bool
				aborted := false
				code, msg := relay(rec, r, provider.Chat, "Claude Code", &Request{Model: "claude-sonnet-5-5", Stream: stream}, events, &u,
					func() { aborted = true }, nil, func(_, _ string, o bool) { ok = o })
				if msg == "" || ok {
					t.Fatalf("status %d, failed %q, ended ok %v:\n%s", code, msg, ok, rec.Body.String())
				}
				if stream {
					if !strings.Contains(rec.Body.String(), `"error":{`) || strings.Contains(rec.Body.String(), "[DONE]") {
						t.Fatalf("a stream finished as a reply:\n%s", rec.Body.String())
					}
					return
				}
				if code != 502 || !aborted || strings.Contains(rec.Body.String(), `"choices"`) {
					t.Fatalf("status %d, aborted %v:\n%s", code, aborted, rec.Body.String())
				}
			})
		}
	}
}
