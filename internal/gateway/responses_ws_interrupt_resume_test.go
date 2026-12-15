package gateway

import (
	"context"
	"encoding/json"
	"testing"
)

func TestInterruptedSocketOnlyKeepsDeliveredCalls(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := &socketTurnWriter{ctx: ctx, rs: &responsesSocket{}}
	err := w.event([]byte(`{"type":"response.output_item.done","item":{"type":"function_call","call_id":"call_unseen"}}`))
	if err == nil || len(w.items) != 0 {
		t.Errorf("failed write recorded %d items, error %v", len(w.items), err)
	}
	items := []json.RawMessage{
		json.RawMessage(`{"type":"function_call_output","call_id":"out"}`),
		json.RawMessage(`{"type":"reasoning","id":"rs_1"}`),
		json.RawMessage(`{"type":"message","call_id":"metadata"}`),
		json.RawMessage(`{"type":"function_call","call_id":"seen"}`),
		json.RawMessage(`{"type":"reasoning","id":"rs_2"}`),
		json.RawMessage(`{"type":"message","role":"assistant"}`),
	}
	calls := interruptedCalls(items)
	if len(calls) != 2 || string(calls[0]) != string(items[1]) || string(calls[1]) != string(items[3]) {
		t.Fatalf("interrupted history, want rs_1 and the call: %s", calls)
	}
	if got := interruptedCalls(items[4:]); len(got) != 0 {
		t.Fatalf("reasoning and a message with no call kept: %s", got)
	}
}
