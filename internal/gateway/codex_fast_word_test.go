package gateway

import (
	"testing"

	"github.com/tidwall/gjson"
)

// fastTier changes "fast" alone, and only as a top-level string; every
// other body comes back byte for byte.
func TestFastTier(t *testing.T) {
	if got := gjson.GetBytes(fastTier([]byte(`{"model":"m","service_tier":"fast","input":"hi"}`)), "service_tier").String(); got != "priority" {
		t.Errorf("fast went as %q", got)
	}
	for _, in := range []string{
		`{"model":"m","service_tier":"priority"}`,
		`{"model":"m","service_tier":"flex"}`,
		`{"model":"m","service_tier":"Fast"}`,
		`{"model":"m","metadata":{"service_tier":"fast"}}`,
		`{"model":"m","service_tier":["fast"]}`,
		`{"model":"m"}`,
		`not json`,
	} {
		if got := string(fastTier([]byte(in))); got != in {
			t.Errorf("fastTier(%s) = %s", in, got)
		}
	}
}
