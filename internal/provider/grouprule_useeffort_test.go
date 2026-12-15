package provider

import (
	"encoding/json"
	"strings"
	"testing"
)

// #2633: a rule's useEffort is one of Efforts, saved lowercased; anything
// else is refused when the group is saved, and a pause takes none.
func TestCleanRulesUseEffort(t *testing.T) {
	members := []string{"a/m", "b/big"}
	got, err := cleanRules([]Rule{{Use: "a/m", Tokens: 10, UseEffort: " LOW "}, {Use: "b/big", Images: true}}, members)
	if err != nil || got[0].UseEffort != "low" || got[1].UseEffort != "" {
		t.Fatalf("%+v %v", got, err)
	}
	b, _ := json.Marshal(got)
	if !strings.Contains(string(b), `"useEffort":"low"`) || strings.Count(string(b), "useEffort") != 1 {
		t.Fatal(string(b))
	}
	for _, tc := range []struct {
		rule Rule
		err  string
	}{
		{Rule{Use: "a/m", Tokens: 10, UseEffort: "huge"}, "one of low, medium, high, xhigh, max"},
		{Rule{Use: "a/m", Tokens: 10, UseEffort: "on"}, "not \"on\""},
		{Rule{Use: "a/m", Tokens: 10, UseEffort: "minimal"}, "not \"minimal\""},
		{Rule{Use: "a/m", Pause: true, Agents: []string{"codex"}, UseEffort: "low"}, "a pause sends nothing"},
	} {
		if _, err := cleanRules([]Rule{tc.rule}, members); err == nil || !strings.Contains(err.Error(), tc.err) {
			t.Errorf("%+v: %v, want …%s", tc.rule, err, tc.err)
		}
	}
}
