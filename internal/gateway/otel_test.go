package gateway

import (
	"testing"
)

func TestOTelClaudeHelperClassification(t *testing.T) {
	for _, agent := range []string{"claude", "claude-desktop"} {
		for _, tc := range []struct{ body, kind, want string }{
			{`{"model":"claude-haiku","max_tokens":200,"messages":[]}`, "", "auxiliary"},
			{`{"model":"claude-sonnet","max_tokens":4096,"tools":[]}`, "", "auxiliary"},
			{`{"model":"claude-haiku","max_tokens":4096,"tools":[{"name":"Read"}]}`, "", ""},
			{`{"max_tokens":8192}`, "", ""},
			{`{"max_tokens":200}`, "title_generation", "title_generation"},
			{`{broken`, "", ""},
		} {
			if got := observedKind(agent, tc.kind, []byte(tc.body)); got != tc.want {
				t.Fatalf("%s %s: %q want %q", agent, tc.body, got, tc.want)
			}
		}
	}
	if got := observedKind("codex", "", []byte(`{"max_tokens":200}`)); got != "" {
		t.Fatal("Claude heuristic applied to Codex")
	}
}
