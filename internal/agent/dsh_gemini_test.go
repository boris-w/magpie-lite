package agent

import (
	"testing"

	"github.com/yetone/magpie/internal/usage"
)

// DSH's Gemini route goes out through Google's SDK, whose User-Agent comes
// first and DSH's after it (captured from dsh 0.2.2-rc.5 against a fake
// Gemini endpoint), with the plain token: its calls are DSH's, so the
// gateway's DSH handling (dshCompactTo) and the usage pages count them as
// they do the other routes'. The SDK alone, as agy sends it, is still no
// agent, and neither is a name in a comment.
func TestDshGeminiRouteIsDsh(t *testing.T) {
	const ua = "google-genai-sdk/2.32.0 gl-node/v25.8.2, deepseek-harness/0.2.2-rc.5 (+https://github.com/deepseek-ai/deepseek-harness) dsh-profile/headless"
	if a := usage.AgentOf(ua); a != "dsh" {
		t.Errorf("DSH's Gemini route reads as %q", a)
	}
	for ua, want := range map[string]string{
		"google-genai-sdk/1.71.0 gl-go/go1.28-20260721-RC03 cl/951519500":        "google-genai-sdk",
		"google-genai-sdk/2.32.0 gl-node/v25.8.2 (compatible; deepseek-harness)": "google-genai-sdk",
		"OpenAI/Python 1.54.0": "OpenAI",
		"deepseek-harness/0.2.2-rc.5 (+https://github.com/deepseek-ai/deepseek-harness)": "dsh",
		"MyApp/2.0 deepseek-harness/0.2.2":                                               "MyApp",
	} {
		if a := usage.AgentOf(ua); a != want {
			t.Errorf("%q reads as %q, want %q", ua, a, want)
		}
	}
}
