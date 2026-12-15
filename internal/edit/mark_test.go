package edit

import (
	"strings"
	"testing"
)

// marking says "N" for any value on port 3425, as agent.lineNote does for
// the gateway's
func marking(t *testing.T) {
	t.Helper()
	Mark = func(table, key, value string) string {
		if strings.Contains(value, ":3425") {
			if table != "" {
				return "T " + table
			}
			return "N"
		}
		return ""
	}
	t.Cleanup(func() { Mark = nil })
}

func TestMarkYAML(t *testing.T) {
	marking(t)
	p := tmpFile(t, "config.yaml", "model:\n  default: gpt-5\n")
	if err := SetYAML(p, KV{Path: "model.base_url", Value: "http://127.0.0.1:3425/v1"}); err != nil {
		t.Fatal(err)
	}
	got := read(t, p)
	if !strings.Contains(got, "  # magpie: T model\n  base_url: http://127.0.0.1:3425/v1\n") {
		t.Fatalf("got:\n%s", got)
	}
	if err := SetYAML(p, KV{Path: "model.base_url", Value: "https://api.example/v1"}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, p); strings.Contains(got, "magpie:") {
		t.Fatalf("note kept on the user's value:\n%s", got)
	}
}

// A note is a line of its own: a reader that takes the rest of a line for
// its value, as Grok App's does, reads the value as written.
func TestMarkNeverSharesTheValuesLine(t *testing.T) {
	marking(t)
	p := tmpFile(t, "config.toml", "")
	if err := SetTOMLTable(p, "providers.magpie", KV{Path: "base_url", Value: "http://127.0.0.1:3425/v1"}); err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(read(t, p), "\n") {
		if strings.Contains(l, "3425") && strings.Contains(l, "#") {
			t.Fatalf("a note beside the value: %q", l)
		}
	}
	if !strings.Contains(read(t, p), "# magpie: T providers.magpie\nbase_url") {
		t.Fatalf("got:\n%s", read(t, p))
	}
}
