package gateway

import (
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// A group's rules keep a DeepSeek conversation's effort through the same
// pause (keepsEffort): the window comes from coldAfter.
func TestDeepSeekColdAfter(t *testing.T) {
	ds := provider.Provider{ID: "deepseek", Anthropic: "https://api.deepseek.com/anthropic"}
	if got := coldAfter(ds); got != deepseekCold {
		t.Fatalf("DeepSeek's cold is %v, want %v", got, deepseekCold)
	}
	for _, p := range []provider.Provider{
		{ID: "ant", Anthropic: "https://api.anthropic.com"},
		{ID: "relay", Chat: "https://relay.example.com/v1"},
	} {
		if got := coldAfter(p); got != cacheCold {
			t.Fatalf("%s's cold is %v, want %v", p.ID, got, cacheCold)
		}
	}
	at := time.Date(2026, 10, 31, 9, 0, 0, 0, time.UTC)
	tr := turnRule{effort: "high", at: at, answered: at, size: 40_000, cold: coldAfter(ds)}
	if !keepsEffort(tr, "low", 41_000, at.Add(26*time.Minute)) {
		t.Fatal("a DeepSeek conversation 26 minutes on dropped its effort")
	}
}
