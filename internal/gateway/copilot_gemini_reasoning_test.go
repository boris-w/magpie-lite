package gateway

import (
	"encoding/json"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

const copilotReasoningText = "The model is checking the request."

func TestCopilotGeminiReasoningTextIsThinkingForMetricsAndContinuation(t *testing.T) {
	chunk := []byte(`data: {"choices":[{"delta":{"reasoning_text":"` + copilotReasoningText + `"}}]}`)
	if content, text, reasoning, _ := timingKind(chunk); !content || text || !reasoning {
		t.Errorf("reasoning_text timing = content %v, text %v, reasoning %v", content, text, reasoning)
	}
	var tail chatTail
	tail.see([]byte(`{"choices":[{"delta":{"reasoning_text":"` + copilotReasoningText + `"}}]}`))
	if tail.void() || tail.said() {
		t.Errorf("reasoning-only chunk void=%v said=%v", tail.void(), tail.said())
	}
}

func TestCopilotGeminiReasoningTextWholeChatDecode(t *testing.T) {
	body := []byte(`{"id":"c1","object":"chat.completion","model":"gemini-4-hydrogen","choices":[{"index":0,"message":{"role":"assistant","content":"answer","reasoning_text":"` + copilotReasoningText + `"},"finish_reason":"stop"}]}`)
	whole := wholeEvents(provider.Chat, body)
	if len(whole) == 0 {
		t.Fatal("whole Chat reply was not recognized")
	}
	var got []Event
	d := &chatDecoder{}
	for _, e := range whole {
		b, err := json.Marshal(e.data)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.decode(string(b), func(ev Event) { got = append(got, ev) }); err != nil {
			t.Fatal(err)
		}
	}
	var thought, text string
	for _, ev := range got {
		switch ev.Kind {
		case KThink:
			thought += ev.Text
		case KText:
			text += ev.Text
		}
	}
	if thought != copilotReasoningText || text != "answer" {
		t.Fatalf("whole Chat decoded thinking %q and text %q", thought, text)
	}
}
