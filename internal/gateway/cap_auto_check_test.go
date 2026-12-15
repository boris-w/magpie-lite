package gateway

import (
	"net/http/httptest"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/provider"
)

// Only Claude Code's own check, on no gateway key, passes the caps: the
// same request on a key shared with others is held as any other, as is a
// main request or another agent's, and another API's.
func TestCapsPassOnlyTheCheck(t *testing.T) {
	check := []byte(autoModeAsk("claude/claude-sonnet-5"))
	r := httptest.NewRequest("POST", "/v1/messages", nil)
	if !capsPass(r, "claude", provider.Anthropic, check) {
		t.Fatal("Claude Code's check on no key held by the caps")
	}
	keyed := r.WithContext(access.WithIdentity(r.Context(), access.Identity{KeyID: "k1", KeyName: "Friend"}))
	if capsPass(keyed, "claude", provider.Anthropic, check) {
		t.Error("the check on a gateway key passes the caps")
	}
	if capsPass(r, "opencode", provider.Anthropic, check) {
		t.Error("another agent's request passes the caps")
	}
	if capsPass(r, "claude", provider.Chat, check) {
		t.Error("a Chat Completions request passes the caps")
	}
	if capsPass(r, "claude", provider.Anthropic, []byte(`{"model":"claude/claude-sonnet-5","max_tokens":50,"messages":[{"role":"user","content":"<transcript> <block>"}]}`)) {
		t.Error("a main request naming the tags passes the caps")
	}
}
