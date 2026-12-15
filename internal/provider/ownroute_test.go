package provider

import (
	"slices"
	"testing"
)

// ownEntries: A vendor, another vendor and a relay all
// serve gpt-6-astra (freefcw on X), the relay first in the order; only the
// relay and Devin serve glm-6.
func ownEntries() []Entry {
	codex := Provider{ID: "codex", Key: "k"}
	devin := Provider{ID: "other-vendor", Key: "k"}
	relay := Provider{ID: "relay"}
	e := func(p Provider, m string) Entry { return Entry{ID: p.ID + "/" + m, Model: m, Provider: &p} }
	return []Entry{
		e(relay, "gpt-6-astra"), e(relay, "glm-6"),
		e(devin, "gpt-6-astra"), e(devin, "glm-6"),
		e(codex, "gpt-6-astra"),
	}
}
func TestOffSpread(t *testing.T) {
	entries := ownEntries()
	if got := offSpreadIn(entries, nil, nil, "codex", "glm-6"); !slices.Equal(got, []string{"relay/glm-6", "other-vendor/glm-6"}) {
		t.Errorf("glm-6: %v", got)
	}
	if got := offSpreadIn(entries, nil, nil, "codex", "gpt-6-astra"); !slices.Equal(got, []string{"relay/gpt-6-astra", "other-vendor/gpt-6-astra", "codex/gpt-6-astra"}) {
		t.Errorf("same name as the client has no special treatment: %v", got)
	}
	one := entries[:2]
	if got := offSpreadIn(one, nil, nil, "codex", "glm-6"); got != nil {
		t.Errorf("one provider: %v", got)
	}
	mine := []Group{{ID: "glm-6", Name: "Mine", Members: []string{"relay/glm-6"}}}
	if got := offSpreadIn(entries, mine, nil, "codex", "glm-6"); got != nil {
		t.Errorf("the user's group: %v", got)
	}
}
