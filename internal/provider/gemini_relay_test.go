package provider

import (
	"testing"
)

func TestGeminiPathModel(t *testing.T) {
	for path, want := range map[string]string{
		"/models/gemini-2.5-pro:streamGenerateContent?alt=sse":        "gemini-2.5-pro",
		"/models/google/gemini-4-neon:generateContent":                "google/gemini-4-neon",
		"/models/" + GeminiModelPath("qwen3:8b") + ":generateContent": "qwen3:8b",
		"/models/a%20b:countTokens":                                   "a b",
		"/models/gemini-2.5-pro":                                      "",
		"/models/:generateContent":                                    "",
		"/v1beta/models/x:generateContent":                            "",
		"":                                                            "",
	} {
		if got := GeminiPathModel(path); got != want {
			t.Errorf("GeminiPathModel(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestGeminiRelay(t *testing.T) {
	for _, c := range []struct {
		p    Provider
		want bool
	}{
		{Provider{ID: "gm", Key: "k", Gemini: "https://api.gmi-serving.com/v1beta"}, true},
		{Provider{ID: "g", Key: "k", Gemini: "https://generativelanguage.googleapis.com/v1beta"}, false},
		{Provider{ID: "g", Key: "k", Gemini: "https://GenerativeLanguage.GoogleAPIs.com./v1beta"}, false},
		{Provider{ID: "c", Key: "k", Chat: "https://api.example.com/v1"}, false},
		{Provider{ID: "v", Key: "k", Gemini: "https://us-central1-aiplatform.googleapis.com/v1", Preset: VertexPreset}, false},
		{Provider{ID: "oc", Key: "k", Gemini: "https://opencode.ai/inference/go/google/v1beta"}, false},
	} {
		if got := c.p.GeminiRelay(); got != c.want {
			t.Errorf("%s %s: GeminiRelay %v, want %v", c.p.ID, c.p.Gemini, got, c.want)
		}
	}
}
