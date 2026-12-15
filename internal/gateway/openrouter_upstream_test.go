package gateway

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// The words people use for OpenRouter's own choice, and slugs as its docs
// spell them; anything else is refused.
func TestCleanUpstream(t *testing.T) {
	for in, want := range map[string]string{"": "", " Auto ": "", "openrouter": "", "off": "", "DeepInfra": "deepinfra", "deepinfra/fp4": "deepinfra/fp4", "google-vertex/global": "google-vertex/global", "z-ai": "z-ai"} {
		if got, err := provider.CleanUpstream(in); err != nil || got != want {
			t.Errorf("CleanUpstream(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"deep infra", "/fp4", "a//b", `x"y`, "a/b/c/d/e", strings.Repeat("a", 81)} {
		if got, err := provider.CleanUpstream(in); err == nil {
			t.Errorf("CleanUpstream(%q) = %q, want an error", in, got)
		}
	}
}
