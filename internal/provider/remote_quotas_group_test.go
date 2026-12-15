package provider

import (
	"testing"
)

func TestCardWantedForGroupPaths(t *testing.T) {
	w := cardWantedFor([]string{"zhipu/glm-5"}, "codex", "home/claude")
	for _, id := range []string{"zhipu", "codex", "home/claude", "home"} {
		if !w(id) {
			t.Errorf("%q not wanted", id)
		}
	}
	for _, id := range []string{"kiro", "home/codex", "codex/x", "group"} {
		if w(id) {
			t.Errorf("%q wanted", id)
		}
	}
}
