package gateway

import (
	"encoding/json"
	"testing"
)

// #2855: a Codex conversation that used OpenAI, then went through magpie to
// DeepSeek, then had magpie disconnected again, was stuck on HTTP 400
// "Invalid 'input[43].content': array too long. Expected an array with
// maximum length 0, but got an array with length 1 instead." — the remote
// compact with it. The reporter's rollout holds the poison: 25 reasoning
// items the DeepSeek phase handed Codex, each with its text in content
// parts and a 38-character encrypted_content of the vendor's own (not the
// gAAAA its GPT-phase items carry), which Codex stores and replays to
// OpenAI when the thread goes back there. OpenAI takes a reasoning item
// sent back only with its content empty (#1411) and cannot open another
// vendor's seal. So what magpie hands a client must be re-sendable to a
// strict Responses upstream: a reasoning item magpie makes, its text a
// summary, nothing sealed — the shape its own translations have always
// given, which the first test pins.

// assertResendable is a reasoning item a client may store and replay where
// OpenAI's rules hold: no content, no seal but OpenAI's own — none here —
// and its reasoning as a summary.
func assertResendable(t *testing.T, it map[string]any, text string) {
	t.Helper()
	if c, ok := it["content"]; ok {
		if parts, _ := c.([]any); len(parts) > 0 {
			t.Errorf("reasoning item carries its text: %v", it)
		}
	}
	if enc, _ := it["encrypted_content"].(string); enc != "" {
		t.Errorf("reasoning item carries a seal that is nobody's here: %q", enc)
	}
	sum, _ := it["summary"].([]any)
	if len(sum) == 0 {
		t.Errorf("reasoning item carries no summary: %v", it)
		return
	}
	p0, _ := sum[0].(map[string]any)
	if s, _ := p0["text"].(string); s != text {
		t.Errorf("summary text %q, want the item's reasoning %q", s, text)
	}
}

// The made item's summary is the item's text once: a vendor that writes
// its reasoning as both summary and content (#2855's later rollout) is not
// handed back the words twice, and an item with no summary key at all is
// made over, not a panic.
func TestMadeReasoningSaysItsTextOnce(t *testing.T) {
	for name, raw := range map[string]string{
		"both":       `{"type":"reasoning","id":"rs_1","summary":[{"type":"summary_text","text":"counting the lines"}],"content":[{"type":"reasoning_text","text":"counting the lines"}]}`,
		"no summary": `{"type":"reasoning","id":"rs_1","content":[{"type":"reasoning_text","text":"counting the lines"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			var it map[string]any
			if err := json.Unmarshal(magpieMadeReasoningRaw(json.RawMessage(raw), ""), &it); err != nil {
				t.Fatal(err)
			}
			assertResendable(t, it, "counting the lines")
		})
	}
}
