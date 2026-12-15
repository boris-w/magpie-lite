package provider

import (
	"testing"
)

// Codex's own compaction (#1099) is offered only where the wire carries
// it: a Responses API, a ChatGPT account, GitHub Copilot. Another agent's
// sign-in, a plugin's, and a provider without a Responses API can't be
// set to it; a model a provider asks on another API isn't compacted there.
func TestCarriesCompaction(t *testing.T) {
	for _, tt := range []struct {
		name string
		p    Provider
		want bool
	}{
		{"a relay on Responses", Provider{Responses: "https://relay.example/v1"}, true},
		{"chat completions only", Provider{Chat: "https://relay.example/v1"}, false},
		{"anthropic only", Provider{Anthropic: "https://relay.example"}, false},
	} {
		if got := tt.p.CarriesCompaction(); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
	on := Provider{Responses: "https://relay.example/v1", NativeCompaction: true}
	if !on.CompactsOn("m") {
		t.Error("a relay set to compact natively doesn't")
	}
	on.NativeCompaction = false
	if on.CompactsOn("m") {
		t.Error("a relay not set to compacts natively")
	}
	chat := Provider{Chat: "https://relay.example/v1", NativeCompaction: true}
	if chat.CompactsOn("m") {
		t.Error("a chat-only relay compacts natively")
	}
}
