package gateway

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// The report gives the text and final delta, rather than a captured stream
// (#6595, roeseth). The remaining frames use the Messages SSE wire shape
func stopSequenceStream(reason, sequence string) string {
	return sse(
		`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_stop","type":"message","role":"assistant","model":"claude-opus-4.8","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":12,"output_tokens":0}}}`,
		`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`event: content_block_delta`+"\n"+`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"one two "}}`,
		`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
		`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":`+reason+`,"stop_sequence":`+sequence+`},"usage":{"output_tokens":3}}`,
		`event: message_stop`+"\n"+`data: {"type":"message_stop"}`,
	)
}

func TestTranslatedMessagesRetainsStopSequence(t *testing.T) {
	stream := stopSequenceStream(`"stop_sequence"`, `"STOP"`)
	var lines []string
	if err := readSSE(strings.NewReader(stream), func(_, data string) error {
		lines = append(lines, data)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, ev := range translateStream(t, provider.Anthropic, provider.Anthropic, lines...) {
		if ev["type"] == "message_delta" {
			delta := ev["delta"].(map[string]any)
			if delta["stop_reason"] != "stop_sequence" || delta["stop_sequence"] != "STOP" {
				t.Fatalf("translated stream stop = %v", delta)
			}
			return
		}
	}
	t.Fatal("translated stream has no message_delta")
}

func TestMessagesStopMetadataFollowsCurrentStop(t *testing.T) {
	for _, tc := range []struct {
		name, after, want string
	}{
		{"later stop", `{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null}}`, "end_turn"},
		{"tool call", `{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"lookup","input":{}}}`, "tool_use"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := translateWhole(t, provider.Anthropic, provider.Anthropic,
				`{"type":"message_delta","delta":{"stop_reason":"stop_sequence","stop_sequence":"STOP"}}`, tc.after)
			if out["stop_reason"] != tc.want || out["stop_sequence"] != nil {
				t.Fatalf("current stop kept stale sequence metadata: %v", out)
			}
		})
	}
}

func TestMessagesStopMappingWithoutAnthropicMetadata(t *testing.T) {
	for _, tc := range []struct {
		finish, want string
	}{
		{"stop", "end_turn"},
		{"length", "max_tokens"},
		{"tool_calls", "tool_use"},
		{"content_filter", "refusal"},
	} {
		t.Run(tc.finish, func(t *testing.T) {
			out := translateWhole(t, provider.Chat, provider.Anthropic,
				`{"id":"c1","choices":[{"delta":{"content":"one two "},"finish_reason":"`+tc.finish+`"}]}`)
			if out["stop_reason"] != tc.want || out["stop_sequence"] != nil {
				t.Fatalf("Chat stop was not mapped to Messages: %v", out)
			}
		})
	}
	// Anthropic-shaped relays sometimes use Chat finish reasons; keep the
	// compatibility mapping instead of telling a Messages client those names
	for _, reason := range []string{"length", "tool_calls", "function_call", "content_filter"} {
		t.Run("relay/"+reason, func(t *testing.T) {
			want := map[string]string{"length": "max_tokens", "tool_calls": "tool_use", "function_call": "tool_use", "content_filter": "refusal"}[reason]
			out := translateWhole(t, provider.Anthropic, provider.Anthropic,
				`{"type":"message_delta","delta":{"stop_reason":"`+reason+`","stop_sequence":null}}`)
			if out["stop_reason"] != want || out["stop_sequence"] != nil {
				t.Fatalf("relay stop was not mapped to Messages: %v", out)
			}
		})
	}
}
