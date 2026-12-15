package edit

import (
	"testing"
)

func TestYAMLNestedAcceptsFlowRoot(t *testing.T) {
	p := tmpFile(t, "config.yaml", "{model: {default: old}, other: keep}\n")
	if err := SetYAML(p, KV{"model.default", "new"}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, p); got != "{model: {default: new}, other: keep}\n" {
		t.Fatalf("flow mapping changed: %q", got)
	}
}
