package gateway

import (
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// Only Vertex AI's Gemini image models are drawn so: AI Studio's key keeps
// its own generateContent, a relay's gemini-3.1-flash-image (named with
// google/ or not) stays on chat completions, and at Vertex AI a partner
// model, Claude and an Imagen are no Gemini drawers.
func TestVertexGeminiDrawOnlyForVertex(t *testing.T) {
	studio := provider.Provider{ID: "gemini", Chat: "https://generativelanguage.googleapis.com/v1beta/openai", Key: "k"}
	relay := provider.Provider{ID: "relay", Chat: "https://relay.example/v1", Key: "k"}
	openrouter := provider.Provider{ID: "openrouter", Chat: "https://openrouter.ai/api/v1", Key: "k"}
	vertex := provider.Provider{ID: "google-vertex", Preset: provider.VertexPreset, Vertex: &provider.Vertex{Project: "proj-1", Location: "global"}}
	for _, c := range []struct {
		p     provider.Provider
		model string
		via   drawVia
		vtx   bool
	}{
		{studio, "gemini-3.1-flash-image", viaGemini, false},
		{relay, "gemini-3.1-flash-image", viaChat, false},
		{relay, "google/gemini-3.1-flash-image", viaChat, false},
		{openrouter, "google/gemini-3.1-flash-image", viaChat, false},
		{vertex, "gemini-3.1-flash-image", viaGemini, true},
		{vertex, "google/gemini-3.1-flash-image", viaGemini, true},
		{vertex, "models/gemini-2.5-flash-image", viaGemini, true},
		{vertex, "deepseek-ai/deepseek-v4.1-flash-maas", viaChat, false},
		{vertex, "claude-opus-5-5", viaChat, false},
		{vertex, "imagen-4.0-generate-001", viaImages, false},
	} {
		if got := viaFor(c.p, c.model); got != c.via {
			t.Errorf("%s %s: drawn on %s, want %s", c.p.ID, c.model, got, c.via)
		}
		if got := vertexDrawsGemini(c.p, c.model); got != c.vtx {
			t.Errorf("%s %s: Vertex Gemini drawer %v, want %v", c.p.ID, c.model, got, c.vtx)
		}
	}
}
