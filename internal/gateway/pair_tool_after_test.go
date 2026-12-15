package gateway

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// shapes is each item's type:call_id, in order.
func shapes(in []map[string]any) []string {
	var out []string
	for _, it := range in {
		id, _ := it["call_id"].(string)
		out = append(out, fmt.Sprint(it["type"])+":"+id)
	}
	return out
}

// openaiPairing answers a Responses input as OpenAI's Responses API and
// the ChatGPT backend check it: each call wants its output after it, and
// each output a call before it. "" when the exchange pairs.
func openaiPairing(body []byte) string {
	var q struct {
		Input []map[string]any `json:"input"`
	}
	if json.Unmarshal(body, &q) != nil {
		return "unreadable body"
	}
	open := map[string]int{}
	for _, it := range q.Input {
		id, _ := it["call_id"].(string)
		switch it["type"] {
		case "function_call", "custom_tool_call":
			open[id]++
		case "function_call_output", "custom_tool_call_output":
			if open[id] == 0 {
				return "No tool call found for function call output with call_id " + id + "."
			}
			open[id]--
		}
	}
	for _, it := range q.Input {
		id, _ := it["call_id"].(string)
		if (it["type"] == "function_call" || it["type"] == "custom_tool_call") && open[id] > 0 {
			return "No tool output found for function call " + id + "."
		}
	}
	return ""
}

// JiYiice on X: Pi through magpie on a ChatGPT account's model, with a
// context-compression proxy in front ("billion-context") whose own
// "compress" call reached magpie with no result after it, its result
// before it. The ChatGPT backend refused every retry of the conversation:
// "No tool output found for function call
// call_3fb6650014564573902ff01943f48f2e". pairToolItems counted a result
// anywhere in the input as the call's answer, so a call answered only
// before itself, or a call id used again after its first exchange, went
// unanswered.
func TestPairToolItemsWantsTheResultAfterItsCall(t *testing.T) {
	const id = "call_3fb6650014564573902ff01943f48f2e"
	// the call's only result sits before it: the result itself goes after
	// the call, so what it said is kept and no id is answered twice
	got := pairToolItems([]byte(`{"model":"m","input":[` +
		`{"type":"message","role":"user","content":[{"type":"input_text","text":"go"}]},` +
		`{"type":"function_call_output","call_id":"` + id + `","output":"compressed: 40 turns"},` +
		`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]},` +
		`{"type":"function_call","call_id":"` + id + `","name":"compress","arguments":"{}"},` +
		`{"type":"message","role":"user","content":[{"type":"input_text","text":"go on"}]}]}`))
	in := inputOf(t, got)
	want := []string{"message:", "message:", "function_call:" + id, "function_call_output:" + id, "message:"}
	if s := shapes(in); strings.Join(s, ",") != strings.Join(want, ",") {
		t.Fatalf("items %v, want %v", s, want)
	}
	if in[3]["output"] != "compressed: 40 turns" {
		t.Fatalf("the call's own result was not kept: %v", in[3])
	}
	if refusal := openaiPairing(got); refusal != "" {
		t.Fatalf("OpenAI would refuse: %s\n%s", refusal, got)
	}

	// an id used again after its first exchange: the second call gets its
	// own result, the first exchange stays as it was
	got = pairToolItems([]byte(`{"model":"m","input":[` +
		`{"type":"function_call","call_id":"` + id + `","name":"compress","arguments":"{}"},` +
		`{"type":"function_call_output","call_id":"` + id + `","output":"first"},` +
		`{"type":"message","role":"user","content":[{"type":"input_text","text":"more"}]},` +
		`{"type":"function_call","call_id":"` + id + `","name":"compress","arguments":"{}"},` +
		`{"type":"message","role":"user","content":[{"type":"input_text","text":"go on"}]}]}`))
	in = inputOf(t, got)
	want = []string{"function_call:" + id, "function_call_output:" + id, "message:", "function_call:" + id, "function_call_output:" + id, "message:"}
	if s := shapes(in); strings.Join(s, ",") != strings.Join(want, ",") {
		t.Fatalf("items %v, want %v", s, want)
	}
	if in[1]["output"] != "first" || in[4]["output"] != interruptedTool {
		t.Fatalf("results %v / %v", in[1], in[4])
	}

	// in a batch of calls, the early result goes after the batch's
	// results, never between two calls; a custom call takes its own kind
	got = pairToolItems([]byte(`{"model":"m","input":[` +
		`{"type":"custom_tool_call_output","call_id":"p1","output":"patched"},` +
		`{"type":"message","role":"user","content":[{"type":"input_text","text":"go"}]},` +
		`{"type":"custom_tool_call","call_id":"p1","name":"apply_patch","input":"x"},` +
		`{"type":"function_call","call_id":"c2","name":"echo","arguments":"{}"},` +
		`{"type":"function_call_output","call_id":"c2","output":"two"}]}`))
	in = inputOf(t, got)
	want = []string{"message:", "custom_tool_call:p1", "function_call:c2", "function_call_output:c2", "custom_tool_call_output:p1"}
	if s := shapes(in); strings.Join(s, ",") != strings.Join(want, ",") {
		t.Fatalf("items %v, want %v", s, want)
	}
	if in[4]["output"] != "patched" {
		t.Fatalf("the custom call's own result was not kept: %v", in[4])
	}

	// a result of another kind than its call isn't taken for it: the call
	// gets a synthetic one, and the other stays where it was
	got = pairToolItems([]byte(`{"model":"m","input":[` +
		`{"type":"function_call_output","call_id":"p1","output":"other kind"},` +
		`{"type":"custom_tool_call","call_id":"p1","name":"apply_patch","input":"x"}]}`))
	in = inputOf(t, got)
	want = []string{"function_call_output:p1", "custom_tool_call:p1", "custom_tool_call_output:p1"}
	if s := shapes(in); strings.Join(s, ",") != strings.Join(want, ",") {
		t.Fatalf("items %v, want %v", s, want)
	}
}
