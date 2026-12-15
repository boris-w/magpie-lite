package gateway

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// Only Gemini needs the user to speak first: a Chat, Responses or Anthropic
// upstream is sent the history as the client gave it.
func TestNonGeminiHistoryOpeningWithModelUntouched(t *testing.T) {
	r, err := parseChat([]byte(`{"model":"x","messages":[
		{"role":"assistant","content":"I looked at the repo earlier."},
		{"role":"user","content":"go on"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, proto := range []provider.Protocol{provider.Chat, provider.Responses, provider.Anthropic} {
		b, err := build(proto, r, "some-model", "example.com", false)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "Continuing from previous AI thoughts") {
			t.Errorf("%s: a user turn was put before the history:\n%s", proto, b)
		}
	}
}
