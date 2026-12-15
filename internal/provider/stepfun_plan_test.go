package provider

import (
	"testing"
)

func TestStepFunSite(t *testing.T) {
	for base, want := range map[string]string{
		"https://api.stepfun.ai/step_plan/v1": "ai",
		"https://api.stepfun.com/v1":          "com",
		"https://api.deepseek.com/v1":         "",
	} {
		if got := StepFunSite(Provider{Chat: base}); got != want {
			t.Errorf("%s: %q, want %q", base, got, want)
		}
	}
}
