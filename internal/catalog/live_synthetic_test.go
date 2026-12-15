package catalog

import (
	"slices"
	"testing"
)

// Decorate still gives a model the catalog's levels over its list's, for
// every vendor; KeepListedLevels, which only Synthetic's lists go through,
// gives the list's back, and leaves a model its list gave none.
func TestListedLevelsKeptOnlyWhenAsked(t *testing.T) {
	known := []Model{{ID: "model", Efforts: []string{"low", "high"}, Provider: "vendor"}, {ID: "bare", Efforts: []string{"low"}}}
	live := []Model{{ID: "model", Efforts: []string{"none", "xhigh", "max"}}, {ID: "bare"}}
	got := Decorate(live, known)
	if !slices.Equal(got[0].Efforts, []string{"low", "high"}) {
		t.Errorf("Decorate kept the list's levels: %v", got[0].Efforts)
	}
	KeepListedLevels(got, live)
	if !slices.Equal(got[0].Efforts, []string{"none", "xhigh", "max"}) {
		t.Errorf("listed levels not kept: %v", got[0].Efforts)
	}
	if !slices.Equal(got[1].Efforts, []string{"low"}) {
		t.Errorf("a model listed with no levels lost the catalog's: %v", got[1].Efforts)
	}
}

// Only Synthetic's own host is read by its rules.
func TestSyntheticAPIIsItsHostOnly(t *testing.T) {
	for base, want := range map[string]bool{
		"https://api.synthetic.new/openai/v1":  true,
		" https://API.synthetic.new/anthropic": true,
		"https://api.synthetic.new.example/v1": false,
		"https://relay.example/synthetic/v1":   false,
		"":                                     false,
	} {
		if got := SyntheticAPI(base); got != want {
			t.Errorf("SyntheticAPI(%q) = %v, want %v", base, got, want)
		}
	}
}
