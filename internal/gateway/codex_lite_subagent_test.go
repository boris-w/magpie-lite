package gateway

import (
	"encoding/json"
	"testing"
)

// Lite's shape is taken off only where it doesn't belong: a request that
// isn't Lite is the same bytes, and reasoning keeps its other keys.
func TestFromLite(t *testing.T) {
	plain := `{"model":"m","reasoning":{"effort":"high","summary":"auto"},"input":[{"type":"message","role":"user","content":"hi, context"}]}`
	if got := string(fromLite([]byte(plain))); got != plain {
		t.Fatalf("a request that isn't Lite changed: %s", got)
	}
	lite := `{"model":"m","reasoning":{"effort":"high","summary":"auto","context":"all_turns"},"input":[]}`
	var q struct {
		Reasoning map[string]any `json:"reasoning"`
		Input     []any          `json:"input"`
	}
	if err := json.Unmarshal(fromLite([]byte(lite)), &q); err != nil {
		t.Fatal(err)
	}
	if len(q.Reasoning) != 2 || q.Reasoning["effort"] != "high" || q.Reasoning["summary"] != "auto" || q.Input == nil {
		t.Fatalf("got %v", q)
	}
}
