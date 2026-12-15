package gateway

import (
	"strings"
	"testing"
)

func TestJoinKeyName(t *testing.T) {
	long := strings.Repeat("é", 200)
	for in, want := range map[string]string{
		"  Studio\tMac\x00 ": "Studio Mac",
		"":                   "Joined from 10.0.0.2",
		long:                 strings.Repeat("é", 119) + "…",
	} {
		if got := joinKeyName(in, "10.0.0.2"); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if got := joinKeyName("", ""); got != "Joined" {
		t.Error(got)
	}
}
