package gateway

import (
	"testing"
)

// What persistent is fitted to, as fitEffort and the Responses reader see it.
func TestPersistentFits(t *testing.T) {
	astra := []string{"low", "medium", "high", "xhigh", "max", "ultra", "persistent"}
	for _, c := range []struct {
		want   string
		levels []string
		fit    string
	}{
		{"persistent", astra, "persistent"},
		{"persistent", astra[:6], "max"},
		{"persistent", []string{"low", "medium", "high"}, "high"},
		{"persistent", nil, "max"},
		{"max", astra, "max"},
		{"ultra", astra, "max"},
	} {
		if got := fitEffort(c.want, c.levels); got != c.fit {
			t.Errorf("fitEffort(%s, %v) = %q, want %q", c.want, c.levels, got, c.fit)
		}
	}
	for in, want := range map[string]string{"disabled": "persistent", "Disabled": "persistent", "persistent": "persistent", "high": "high", "none": "low", "": ""} {
		if got := responsesEffort(in); got != want {
			t.Errorf("responsesEffort(%q) = %q, want %q", in, got, want)
		}
	}
	// Chat's and Anthropic's "disabled" is no level, as before
	if got := effortOf("disabled"); got != "" {
		t.Errorf(`effortOf("disabled") = %q`, got)
	}
}
