package provider

import (
	"testing"

	"github.com/yetone/magpie/internal/catalog"
)

func TestWithDevinContexts(t *testing.T) {
	// the CLI list last read is the truth for what it names: models.dev has no
	// swe-2, and its glm-5.2 (1M) isn't the 200K Devin serves
	devinFamiliesCached([]DevinFamily{
		{UID: "swe-2", Label: "SWE-2", Models: []catalog.Model{{ID: "swe-2-high", Context: 262000, Output: 128000}}},
		{UID: "glm-5.2", Label: "GLM-5.2", Models: []catalog.Model{
			{ID: "glm-5-2", Context: 200000, Output: 128000},
			{ID: "glm-5-2-1m", Context: 1000000, Output: 128000},
		}},
	})
	t.Cleanup(func() { devinFamiliesCached(nil) })
	saved := withDevinContexts([]catalog.Model{
		{ID: "glm-5-2", Context: 1000000, Output: 131072}, // an older magpie's models.dev numbers
		{ID: "glm-5-2-1m"},
		{ID: "swe-2-high"},
		{ID: "glm-5.2"},
		{ID: "nobody-high"},
	})
	if saved[0].Context != 200000 || saved[0].Output != 128000 {
		t.Fatalf("Devin's numbers over models.dev's: %+v", saved[0])
	}
	if saved[1].Context != 1000000 || saved[1].Output != 128000 {
		t.Fatalf("a variant's own numbers: %+v", saved[1])
	}
	if saved[2].Context != 262000 || saved[2].Output != 128000 {
		t.Fatalf("a model models.dev doesn't have: %+v", saved[2])
	}
	if saved[3].Context != 200000 || saved[3].Output != 128000 {
		t.Fatalf("a family id: %+v", saved[3])
	}
	if saved[4].Context != 0 || saved[4].Output != 0 {
		t.Fatalf("a model nobody names stays unset: %+v", saved[4])
	}
	// what Devin's list doesn't name (once it has been read) keeps models.dev's
	if w := catalog.ContextOf("claude-opus-5-5"); w > 0 {
		if m := withDevinContexts([]catalog.Model{{ID: "claude-opus-5-5-high-fast"}})[0]; m.Context != w {
			t.Fatalf("models.dev fallback: %+v", m)
		}
	}
}
