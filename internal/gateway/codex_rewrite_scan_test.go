package gateway

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// The rewrites a Codex request goes through on its way (#1532, #2354):
// a turn with nothing for one to do isn't decoded by it, and what each
// writes is what it wrote when it decoded every turn.

// codexSession is a Codex conversation of n exchanges, as Codex sends one to
// a provider named "OpenAI": its messages' metadata, sealed reasoning,
// calls of each kind with OpenAI's ids, and items marked by f.
func codexSession(n int, f func(i int, it map[string]any)) []byte {
	para := strings.Repeat("reads the file <a> & splits it \"reasoning\" on lines é 漢字\n", 8)
	meta := map[string]any{"turn_id": "t1"}
	var items []any
	add := func(it map[string]any) {
		f(len(items), it)
		items = append(items, it)
	}
	for i := range n {
		add(map[string]any{"type": "message", "role": "user", "id": fmt.Sprintf("msg_u%d", i), "content": []any{map[string]any{"type": "input_text", "text": para}}, "internal_chat_message_metadata_passthrough": meta})
		add(map[string]any{"type": "reasoning", "id": fmt.Sprintf("rs_%d", i), "summary": []any{map[string]any{"type": "summary_text", "text": para}}, "content": []any{}, "encrypted_content": "gAAAA" + strings.Repeat("x", 200)})
		add(map[string]any{"type": "function_call", "id": fmt.Sprintf("fc_%d", i), "call_id": fmt.Sprintf("call_%d", i), "name": "shell", "arguments": `{"cmd":"ls"}`})
		add(map[string]any{"type": "function_call_output", "call_id": fmt.Sprintf("call_%d", i), "output": para})
		add(map[string]any{"type": "custom_tool_call", "id": fmt.Sprintf("ctc_%d", i), "call_id": fmt.Sprintf("cc_%d", i), "name": "apply_patch", "input": para})
		add(map[string]any{"type": "tool_search_call", "id": fmt.Sprintf("tsc_%d", i), "call_id": fmt.Sprintf("ts_%d", i), "execution": "client", "arguments": map[string]any{"q": "x"}})
		add(map[string]any{"type": "message", "role": "assistant", "id": fmt.Sprintf("msg_a%d", i), "content": []any{map[string]any{"type": "output_text", "text": para}}})
	}
	b, _ := json.Marshal(map[string]any{"model": "gpt-5.5", "instructions": para, "input": items, "store": false, "stream": true,
		"include": []string{"reasoning.encrypted_content"}, "tools": []any{map[string]any{"type": "function", "name": "shell"}}})
	return b
}

// Writing a long body back, split at its items, takes an allocation or
// two: encoding/json grew its buffer a step at a time, after scanning
// each value a byte a call (#1532).
func TestMarshalRawAllocatesOnce(t *testing.T) {
	if raceOn {
		t.Skip("under -race sync.Pool drops what json.Marshal's encoders keep, so each item allocates afresh")
	}
	q, err := rawObject(codexSession(60, func(int, map[string]any) {}))
	if err != nil {
		t.Fatal(err)
	}
	items, _ := rawArray(q["input"])
	if a := testing.AllocsPerRun(5, func() { marshalPlain(items) }); a > 2 {
		t.Errorf("marshalPlain of %d items: %v allocations", len(items), a)
	}
	if a := testing.AllocsPerRun(5, func() { marshalJSON(q) }); a > 3 {
		t.Errorf("marshalJSON of a body's members: %v allocations", a)
	}
}

// What the rewrites were before they looked before decoding (#1532),
// kept to hold them to it.
