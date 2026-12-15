package gateway

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
)

// A magpie passing on a request it was passed adds itself to the chain
// (passOnCaller), so the magpie after it names every computer on the way.
func TestPassOnCallerAddsThisComputer(t *testing.T) {
	const here = "studio"
	was := hostName
	hostName = func() string { return here }
	t.Cleanup(func() { hostName = was })
	for _, tc := range []struct {
		name      string
		c         caller
		via, want string
	}{
		{"an agent here", caller{agent: "pi"}, here, here},
		{"passed on once before", caller{agent: "pi", via: "laptop", chain: []string{"laptop"}}, "laptop", "laptop," + here},
		{"passed on twice before", caller{agent: "pi", via: "laptop", chain: []string{"laptop", "mini"}}, "laptop", "laptop,mini," + here},
	} {
		req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
		passOnCaller(context.WithValue(context.Background(), callerCtx{}, tc.c), req)
		if v, ch := req.Header.Get(ViaHeader), req.Header.Get(ViaChainHeader); v != tc.via || ch != tc.want {
			t.Errorf("%s: sent via %q, chain %q; want %q, %q", tc.name, v, ch, tc.via, tc.want)
		}
		// and the magpie after reads it back
		in := httptest.NewRequest("POST", "/v1/chat/completions", nil)
		in.Header = req.Header.Clone()
		in.Header.Set("User-Agent", "magpie/0.1.0")
		if got := callerFrom(in).chain; strings.Join(got, ",") != tc.want {
			t.Errorf("%s: the next magpie read the chain %q; want %q", tc.name, got, tc.want)
		}
	}
	// a chain that doesn't begin at the agent's computer, or has a part
	// that isn't a name, is the computer alone
	for _, ch := range []string{"elsewhere,mini", "laptop,,mini", "laptop,a b", "laptop" + strings.Repeat(",x", catalog.MaxVia)} {
		in := httptest.NewRequest("POST", "/v1/chat/completions", nil)
		in.Header.Set("User-Agent", "magpie/0.1.0")
		in.Header.Set(AgentHeader, "pi")
		in.Header.Set(ViaHeader, "laptop")
		in.Header.Set(ViaChainHeader, ch)
		if got := callerFrom(in).chain; !slices.Equal(got, []string{"laptop"}) {
			t.Errorf("chain %q was read as %q; want [laptop]", ch, got)
		}
	}
}
