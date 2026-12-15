package gateway

import (
	"testing"
)

// TestAnthropicDecoderKeepsProgressCount: the API leg's decoder carries
// the same beat's count, so a stream from Anthropic's own API keeps it on
// the way to the client too (#5390).
func TestAnthropicDecoderKeepsProgressCount(t *testing.T) {
	var got []Event
	data := `{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"","estimated_tokens":50}}`
	if err := decodeAnthropic(data, func(ev Event) { got = append(got, ev) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Kind != KThink || got[0].Estimated == nil || *got[0].Estimated != 50 {
		t.Fatalf("decoded %+v, want one KThink carrying estimated_tokens 50", got)
	}
}
