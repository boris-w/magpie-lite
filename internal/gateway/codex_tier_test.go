package gateway

import (
	"testing"
)

// withServiceTier sets, replaces or takes out the top-level tier alone,
// every other byte as it came; a nested service_tier is not the request's.
func TestWithServiceTier(t *testing.T) {
	for _, c := range []struct{ in, tier, want string }{
		{`{"model":"m"}`, "priority", `{"service_tier":"priority","model":"m"}`},
		{`{}`, "priority", `{"service_tier":"priority"}`},
		{` { } `, "priority", ` {"service_tier":"priority" } `},
		{`{"model":"m","service_tier":"ultrafast"}`, "priority", `{"service_tier":"priority","model":"m"}`},
		{`{"model":"m","service_tier":"priority"}`, "priority", `{"model":"m","service_tier":"priority"}`},
		{`{"model":"m","service_tier":"priority"}`, "", `{"model":"m"}`},
		{`{"model":"m","service_tier":""}`, "", `{"model":"m"}`},
		{`{"model":"m"}`, "", `{"model":"m"}`},
		{`{"model":"m","metadata":{"service_tier":"flex"}}`, "", `{"model":"m","metadata":{"service_tier":"flex"}}`},
		{`not json`, "priority", `not json`},
	} {
		if got := string(withServiceTier([]byte(c.in), c.tier)); got != c.want {
			t.Errorf("withServiceTier(%s, %q) = %s, want %s", c.in, c.tier, got, c.want)
		}
	}
}
