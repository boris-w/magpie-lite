package provider

import (
	"testing"
)

func TestInstructionsAfterInput(t *testing.T) {
	for model, want := range map[string]bool{
		"gpt-6.2-sol": true, "gpt-6.2-astra": true, "codex/gpt-6.2-sol": true, "GPT-6.3": true, "gpt-7": true, "gpt-7.1-luna": true, "relay/gpt-6.10": true,
		"gpt-6-sol": false, "gpt-6.1-sol": false, "gpt-6": false, "gpt-5.6-sol": false, "gpt-5.5": false, "gpt-4.1": false, "o3": false,
		"claude-opus-5-5": false, "chatgpt-6.2": false, "": false,
	} {
		if got := InstructionsAfterInput(model); got != want {
			t.Errorf("InstructionsAfterInput(%q) = %v, want %v", model, got, want)
		}
	}
}
