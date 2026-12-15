package provider

import (
	"testing"
)

// An oMLX server with no decision model, an older one among them, has
// none: no Jev is made up for it, and its chat models stay chat models.
func TestOMLXWithoutDecisionModels(t *testing.T) {
	ms, err := listedOMLXDecide([]byte(`{"models":[{"id":"Qwen3.8-27B-oQ4e","engine_type":"batched","model_type":"llm","is_hidden":false}]}`))
	if err != nil || len(ms) != 0 {
		t.Fatalf("%v %v", ms, err)
	}
	if _, err := listedOMLXDecide([]byte(`{"detail":"Not Found"}`)); err == nil {
		t.Fatal("a 404's body read as a list")
	}
	p := Provider{ID: "omlx-x", Preset: OMLXPreset, Chat: "http://127.0.0.1:1/v1", Decide: "http://127.0.0.1:1/v1"}
	if got := p.decideListed(); len(got) != 0 {
		t.Fatalf("made up: %v", got)
	}
	if p.Jev() != "" || p.DecidesModel("Qwen3.8-27B-oQ4e") {
		t.Fatalf("Jev: %q", p.Jev())
	}
}
