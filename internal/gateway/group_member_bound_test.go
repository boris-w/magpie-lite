package gateway

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// The same id asked for itself, with no group: a "provider/model" whose
// provider is switched off is refused as that, never sent to another
// vendor that lists the whole id as a model of its own. OpenRouter's own
// id for it, and the bare id with no provider of that name in magpie,
// still reach OpenRouter.
func TestOffProviderModelNotReadAsAnotherVendors(t *testing.T) {
	fresh(t)
	official, router := &keyed{}, &keyed{}
	serveOn(t, "openai", "k-openai", []string{"gpt-6.2-sol"}, official)
	serveOn(t, "openrouter", "k-openrouter", []string{"openai/gpt-6.2-sol", "anthropic/claude-x"}, router)
	if err := provider.SetOff("openai", true); err != nil {
		t.Fatal(err)
	}
	s := New()
	code, body := postAs(t, s, "", `{"model":"openai/gpt-6.2-sol","messages":[{"role":"user","content":"hi"}]}`)
	if code != 404 || !strings.Contains(body, "switched off") || len(router.tried) != 0 || len(official.tried) != 0 {
		t.Fatalf("openai/gpt-6.2-sol with OpenAI off: %d %s, OpenRouter asked %d", code, body, len(router.tried))
	}
	for _, model := range []string{"openrouter/openai/gpt-6.2-sol", "anthropic/claude-x"} {
		router.tried = nil
		if code, body := postAs(t, s, "", `{"model":"`+model+`","messages":[{"role":"user","content":"hi"}]}`); code != 200 || len(router.tried) != 1 {
			t.Fatalf("%s: %d %s, OpenRouter asked %d", model, code, body, len(router.tried))
		}
	}
}
