package gateway

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

func restsOf(cs []candidate) string {
	s := ""
	for _, c := range cs {
		s += c.rest + " "
	}
	return s
}

func TestRouting(t *testing.T) {
	forgetRouting()
	cs := []candidate{{rest: "r#a"}, {rest: "r#b"}, {rest: "r#c"}}
	p := provider.Provider{ID: "r"}
	if got := restsOf(route(p, cs, "m", provider.Chat)); got != "r#a r#b r#c " {
		t.Fatalf("smart: %s", got)
	}

	p.Routing = provider.Rotate
	var firsts string
	for range 4 {
		firsts += route(p, cs, "m", provider.Chat)[0].rest + " "
	}
	if firsts != "r#a r#b r#c r#a " {
		t.Fatalf("in turn: %s", firsts)
	}
	if restsOf(cs) != "r#a r#b r#c " {
		t.Fatal("rotating changed the list it was given")
	}

	p.Routing = provider.Ordered
	if got := restsOf(route(p, cs, "m", provider.Chat)); got != "r#a r#b r#c " {
		t.Fatalf("in order: %s", got)
	}

	p.ID, p.Routing = "u", provider.LeastUsed
	cs = []candidate{{rest: "u#a"}, {rest: "u#b"}, {rest: "u#c"}}
	served("u#a", "u#a", 5000)
	served("u#c", "u#c", 10)
	if got := restsOf(route(p, cs, "m", provider.Chat)); got != "u#b u#c u#a " {
		t.Fatalf("least used: %s", got)
	}
}

// An Anthropic allowance window says when to try again only when it
// refused: one allowed, near its cap or with no status said only renews
// then, and magpie says a Claude account's kept window on every reply of
// its own (#8824).
func TestUnifiedResetSaysWhenOnlyForARefusal(t *testing.T) {
	var h http.Header
	reset := strconv.FormatInt(time.Now().Add(3*time.Hour).Unix(), 10)
	for status, want := range map[string]bool{"allowed": false, "allowed_warning": false, "": false, "rejected": true} {
		h = http.Header{}
		h.Set("Anthropic-Ratelimit-Unified-5h-Reset", reset)
		h.Set("Anthropic-Ratelimit-Unified-5h-Utilization", "0.1")
		if status != "" {
			h.Set("Anthropic-Ratelimit-Unified-5h-Status", status)
		}
		if d := retryAfter(h, time.Now()); (d > 0) != want {
			t.Fatalf("5h window %q: retry after %v", status, d)
		}
	}
	h = http.Header{}
	h.Set("Anthropic-Ratelimit-Unified-Status", "rejected")
	h.Set("Anthropic-Ratelimit-Unified-Reset", reset)
	if d := retryAfter(h, time.Now()); d <= 0 {
		t.Fatalf("the refusal's own reset not read: %v", d)
	}
}
