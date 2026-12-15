package gateway

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// A Gemini that lists a level above high (Gemini 4 Hydrogen's xhigh, as
// Google's model page and models.dev give it) is sent it, and max goes as
// its nearest, xhigh; a Gemini listing high at most (Carbon), or none, is
// still sent high (#6452).
func TestWithGeminiEffortAboveHigh(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	if err := os.WriteFile(catalog.CachePath(), []byte(`{"google-vertex":{"models":{
	  "gemini-4-hydrogen":{"id":"gemini-4-hydrogen","reasoning":true,"reasoning_options":[{"type":"effort","values":["low","medium","high","xhigh"]}]},
	  "gemini-4-carbon":{"id":"gemini-4-carbon","reasoning":true,"reasoning_options":[{"type":"effort","values":["low","medium","high"]}]}}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	for _, c := range []struct{ model, effort, want string }{
		{"gemini-4-hydrogen", "xhigh", "xhigh"},
		{"gemini-4-hydrogen", "max", "xhigh"},
		{"gemini-4-hydrogen", "high", "high"},
		{"gemini-4-carbon", "xhigh", "high"},
		{"gemini-4-carbon", "max", "high"},
		{"gemini-3.9-unlisted", "max", "high"},
	} {
		out := withGeminiEffort([]byte(`{"contents":[]}`), c.model, c.effort)
		if got := gjson.GetBytes(out, "generationConfig.thinkingConfig.thinkingLevel").String(); got != c.want {
			t.Errorf("%s at %s: %s, want %s", c.model, c.effort, got, c.want)
		}
	}
}

// withGeminiEffort writes a Gemini request's thinkingConfig as the model
// takes it, and a Gemini before 2.5, which doesn't think, is left alone.
func TestWithGeminiEffort(t *testing.T) {
	const in = `{"contents":[],"generationConfig":{"temperature":1,"thinkingConfig":{"includeThoughts":true,"thinkingLevel":"HIGH"}}}`
	for _, c := range []struct{ model, effort, want string }{
		{"gemini-2.5-pro", "none", `{"thinkingBudget":128}`},
		{"gemini-2.5-flash", "none", `{"thinkingBudget":0}`},
		{"gemini-2.5-flash-lite", "minimal", `{"includeThoughts":true,"thinkingBudget":4096}`},
		{"models/gemini-2.5-pro", "xhigh", `{"includeThoughts":true,"thinkingBudget":32000}`},
		{"gemini-3-flash-preview", "minimal", `{"includeThoughts":true,"thinkingLevel":"minimal"}`},
		{"gemini-3.1-pro-preview", "none", `{"includeThoughts":true,"thinkingLevel":"low"}`},
		{"gemini-3.1-pro-preview", "medium", `{"includeThoughts":true,"thinkingLevel":"medium"}`},
		{"openai/gpt-5.5", "xhigh", `{"includeThoughts":true,"thinkingLevel":"xhigh"}`},
		{"openai/gpt-5.5", "none", `{"thinkingBudget":0}`},
	} {
		out := withGeminiEffort([]byte(in), c.model, c.effort)
		if got := gjson.GetBytes(out, "generationConfig.thinkingConfig").Raw; got != c.want {
			t.Errorf("%s at %s: %s, want %s", c.model, c.effort, got, c.want)
		}
		if gjson.GetBytes(out, "generationConfig.temperature").Raw != "1" {
			t.Errorf("%s at %s: the rest of generationConfig lost: %s", c.model, c.effort, out)
		}
	}
	if out := withGeminiEffort([]byte(in), "gemini-2.0-flash", "high"); string(out) != in {
		t.Errorf("gemini-2.0: %s", out)
	}
	// a request with no generationConfig is given one
	if got := gjson.GetBytes(withGeminiEffort([]byte(`{"contents":[]}`), "gemini-3-flash", "high"), "generationConfig.thinkingConfig").Raw; got != `{"thinkingLevel":"high"}` {
		t.Errorf("no generationConfig: %s", got)
	}
	// withFixedEffort, which has no model but the one the body names
	if got := gjson.GetBytes(withFixedEffort(provider.Gemini, []byte(`{"model":"gemini-2.5-flash","contents":[]}`), "high"), "generationConfig.thinkingConfig").Raw; got != `{"thinkingBudget":24000}` {
		t.Errorf("withFixedEffort: %s", got)
	}
}
