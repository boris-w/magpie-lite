package gateway

import (
	"encoding/json"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// Devin is given a turn's reasoning without the placeholder a tool turn
// with none gets where the upstream asks for one on each (DeepSeek, the
// plugins of Command Code and Qoder, and an official Moonshot or Kimi
// host): swe-2 would be told a thought it never had. Every other Chat
// upstream is built as before.
func TestDevinReasoningWithoutPlaceholder(t *testing.T) {
	r := &Request{Messages: []Message{
		{Role: "user", Parts: []Part{{Kind: Text, Text: "go"}}},
		{Role: "assistant", Parts: []Part{{Kind: Thinking, Text: "first"}, {Kind: ToolCall, ID: "c1", Name: "Bash", Args: json.RawMessage(`{}`)}}},
		{Role: "user", Parts: []Part{{Kind: ToolResult, CallID: "c1", Text: "ok"}}},
		{Role: "assistant", Parts: []Part{{Kind: ToolCall, ID: "c2", Name: "Bash", Args: json.RawMessage(`{}`)}}},
		{Role: "user", Parts: []Part{{Kind: ToolResult, CallID: "c2", Text: "ok"}}},
	}}
	reasoning := func(host string) []any {
		var m struct{ Messages []map[string]any }
		if err := json.Unmarshal(buildChat(r, "m", host, false), &m); err != nil {
			t.Fatal(err)
		}
		var out []any
		for _, msg := range m.Messages {
			if msg["role"] == "assistant" {
				out = append(out, msg["reasoning_content"])
			}
		}
		return out
	}
	for host, want := range map[string][]any{
		"devin":                    {"first", nil},
		"api.deepseek.com":         {"first", noReasoning},
		provider.CommandCodePlanID: {"first", noReasoning},
		"qoder":                    {"first", noReasoning},
		"qoder-cn":                 {"first", noReasoning},
		"api.moonshot.cn":          {"first", noReasoning},
		"api.kimi.com":             {"first", noReasoning},
		"api.openai.com":           {nil, nil},
		"cursor":                   {nil, nil},
	} {
		if got := reasoning(host); !jsonEqual(got, want) {
			t.Errorf("%s: reasoning_content %q, want %q", host, got, want)
		}
	}
}
