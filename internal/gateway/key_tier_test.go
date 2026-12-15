package gateway

import (
	"net/http/httptest"
	"testing"

	"github.com/yetone/magpie/internal/access"
)

// A Chat request carries the key's tier the same way: the body the route
// goes on with has it, replaced, added or taken away.
func TestKeyTieredChat(t *testing.T) {
	for _, c := range []struct{ set, body, want string }{
		{"", `{"model":"gpt-5","service_tier":"priority"}`, `{"model":"gpt-5","service_tier":"priority"}`},
		{"priority", `{"model":"gpt-5"}`, `{"service_tier":"priority","model":"gpt-5"}`},
		{"priority", `{"model":"gpt-5","service_tier":"flex"}`, `{"service_tier":"priority","model":"gpt-5"}`},
		{"default", `{"model":"gpt-5","service_tier":"priority"}`, `{"model":"gpt-5"}`},
		{"ultrafast", `{"model":"gpt-5"}`, `{"service_tier":"priority","model":"gpt-5"}`},
	} {
		r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
		r = r.WithContext(access.WithIdentity(r.Context(), access.Identity{KeyID: "k", ServiceTier: c.set}))
		if got := string(keyTiered(r, []byte(c.body), "gpt-5")); got != c.want {
			t.Errorf("key %q on %s: %s, want %s", c.set, c.body, got, c.want)
		}
	}
}
