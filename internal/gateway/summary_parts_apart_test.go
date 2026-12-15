package gateway

import (
	"fmt"
	"strings"
	"testing"
)

// summaryHeads are the reasoning summary's headings in 我只会玩单机's
// screenshot on Discord (Pi in Lody, on a ChatGPT sign-in's GPT): each
// part of a summary is a bold heading and its paragraph.
var summaryHeads = []string{"Ran bash", "Preparing 15-minute SQL buckets", "Defining batched trace queries"}

// summaryStream is a ChatGPT backend's reply that reasons in those parts,
// as the backend streams them, then calls a tool.
func summaryStream() []string {
	ev := []string{
		`data: {"type":"response.created","response":{"id":"r1","model":"gpt-6.2-astra"}}`,
		`data: {"type":"response.output_item.added","output_index":0,"item":{"id":"rs_1","type":"reasoning","summary":[]}}`,
	}
	for i, h := range summaryHeads {
		ev = append(ev, fmt.Sprintf(`data: {"type":"response.reasoning_summary_part.added","item_id":"rs_1","output_index":0,"summary_index":%d,"part":{"type":"summary_text","text":""}}`, i))
		for _, d := range []string{"**" + h + "**", "\n\n", "Step ", fmt.Sprint(i), "."} {
			ev = append(ev, fmt.Sprintf(`data: {"type":"response.reasoning_summary_text.delta","item_id":"rs_1","output_index":0,"summary_index":%d,"delta":%q}`, i, d))
		}
		ev = append(ev,
			fmt.Sprintf(`data: {"type":"response.reasoning_summary_text.done","item_id":"rs_1","output_index":0,"summary_index":%d,"text":"**%s**\n\nStep %d."}`, i, h, i),
			fmt.Sprintf(`data: {"type":"response.reasoning_summary_part.done","item_id":"rs_1","output_index":0,"summary_index":%d,"part":{"type":"summary_text","text":"**%s**\n\nStep %d."}}`, i, h, i))
	}
	return append(ev,
		`data: {"type":"response.output_item.done","output_index":0,"item":{"id":"rs_1","type":"reasoning","encrypted_content":"gAAA","summary":[]}}`,
		`data: {"type":"response.output_item.added","output_index":1,"item":{"id":"fc_1","type":"function_call","call_id":"call_1","name":"bash","arguments":""}}`,
		`data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","output_index":1,"delta":"{\"command\":\"ls\"}"}`,
		`data: {"type":"response.output_item.done","output_index":1,"item":{"id":"fc_1","type":"function_call","call_id":"call_1","name":"bash","arguments":"{\"command\":\"ls\"}"}}`,
		`data: {"type":"response.completed","response":{"id":"r1","status":"completed","usage":{"input_tokens":7,"output_tokens":9}}}`)
}

// wantSummary is the reasoning a client reading one text is given: the
// parts apart, as pi-ai's own Responses reader sets them.
func wantSummary() string {
	var parts []string
	for i, h := range summaryHeads {
		parts = append(parts, fmt.Sprintf("**%s**\n\nStep %d.", h, i))
	}
	return strings.Join(parts, "\n\n")
}

// A summary's parts reach a client given reasoning as one text apart, a
// part's heading on its own line: run on, Pi showed "Step 0.**Preparing
// 15-minute SQL buckets**". Read in every protocol a translated reply
// goes out in.
func TestSummaryPartsComeApart(t *testing.T) {
	d := &responsesDecoder{}
	var got strings.Builder
	for _, line := range summaryStream() {
		if err := d.decode(strings.TrimPrefix(line, "data: "), func(e Event) {
			if e.Kind == KThink {
				got.WriteString(e.Text)
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	if got.String() != wantSummary() {
		t.Errorf("reasoning given %q, want %q", got.String(), wantSummary())
	}

	// a second reasoning item starts its own: nothing set before it
	d = &responsesDecoder{}
	got.Reset()
	for _, line := range []string{
		`{"type":"response.output_item.added","output_index":0,"item":{"id":"rs_1","type":"reasoning"}}`,
		`{"type":"response.reasoning_summary_part.added","output_index":0,"summary_index":0}`,
		`{"type":"response.reasoning_summary_text.delta","output_index":0,"summary_index":0,"delta":"one"}`,
		`{"type":"response.output_item.added","output_index":1,"item":{"id":"rs_2","type":"reasoning"}}`,
		`{"type":"response.reasoning_summary_part.added","output_index":1,"summary_index":0}`,
		`{"type":"response.reasoning_summary_text.delta","output_index":1,"summary_index":0,"delta":"two"}`,
	} {
		d.decode(line, func(e Event) {
			if e.Kind == KThinkStart {
				got.WriteString("|")
			}
			if e.Kind == KThink {
				got.WriteString(e.Text)
			}
		})
	}
	if got.String() != "|one|two" {
		t.Errorf("two items' reasoning %q, want each its own with nothing set before it", got.String())
	}
}
