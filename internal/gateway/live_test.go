package gateway

import (
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// liveFor is a counter for a request in flight whose route is rt.
func liveFor(rt *Route, proto provider.Protocol) *liveRow {
	f := &inflight{tr: &trace{}}
	if rt != nil {
		f.route.Store(rt)
	}
	return liveBegin(f, "m", proto)
}

func liveChatEvent(s string) []byte {
	return []byte(`data: {"choices":[{"delta":{"content":"` + s + `"}}]}` + "\n\n")
}

// The gateway's keepalive adds bytes, but neither content nor a newer
// content time: a stuck reply must look still.
func TestLiveHeartbeatIsBytesNotContent(t *testing.T) {
	live := liveFor(nil, provider.Chat)
	live.observe(liveChatEvent("a"))
	b0, c0, at0 := live.totals()
	time.Sleep(5 * time.Millisecond)
	beat := []byte(": keepalive\n")
	live.observe(beat)
	b, c, at := live.totals()
	if b != b0+int64(len(beat)) || c != c0 || at != at0 {
		t.Fatalf("a keepalive: bytes %d→%d, content %d→%d, content at %d→%d", b0, b, c0, c, at0, at)
	}
	live.observe(liveChatEvent("b"))
	if _, _, back := live.totals(); back <= at0 {
		t.Fatalf("content didn't move the time forward: %d then %d", at0, back)
	}
}

func TestCommentOnlyTellsHeartbeatsApart(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{
		{": keepalive\n", true},
		{": keepalive\n\n", true},
		{"\n: ping\r\n\n", true},
		{"", false},
		{"\n\n", false},
		{"data: {\"a\":1}\n\n", false},
		{": keepalive\ndata: {\"a\":1}\n\n", false},
		{"data: {\"a\":\":\"}\n", false},
		{`{"a":1}`, false},
	} {
		if got := commentOnly([]byte(c.in)); got != c.want {
			t.Errorf("commentOnly(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// What counts as content in each protocol, from events as the vendors
// write them.
func TestContentBytesPerProtocol(t *testing.T) {
	for _, c := range []struct {
		name  string
		proto provider.Protocol
		body  string
		want  int
	}{
		{"chat text", provider.Chat, `{"id":"c1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"hello"},"finish_reason":null}]}`, 5},
		{"chat reasoning", provider.Chat, `{"choices":[{"delta":{"reasoning_content":"hm"}}]}`, 2},
		{"chat tool name", provider.Chat, `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"read","arguments":""}}]}}]}`, 4},
		{"chat tool args", provider.Chat, `{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"a\":1}"}}]}}]}`, 7},
		{"chat usage", provider.Chat, `{"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":5}}`, 0},
		{"responses delta", provider.Responses, `{"type":"response.output_text.delta","item_id":"msg_1","output_index":0,"content_index":0,"delta":"abc"}`, 3},
		{"responses done", provider.Responses, `{"type":"response.output_text.done","text":"abc"}`, 0},
		{"responses call", provider.Responses, `{"type":"response.output_item.added","item":{"type":"function_call","name":"shell","arguments":""}}`, 5},
		{"anthropic text", provider.Anthropic, `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"abc"}}`, 3},
		{"anthropic thinking", provider.Anthropic, `{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"de"}}`, 2},
		{"anthropic tool", provider.Anthropic, `{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"grep","input":{}}}`, 4},
		{"anthropic input", provider.Anthropic, `{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"q\":"}}`, 5},
		{"gemini text", provider.Gemini, `{"candidates":[{"content":{"parts":[{"text":"abc"}],"role":"model"}}]}`, 3},
		{"gemini call", provider.Gemini, `{"candidates":[{"content":{"parts":[{"functionCall":{"name":"ls","args":{}}}]}}]}`, 4},
		{"done", provider.Chat, `[DONE]`, 0},
		{"empty", provider.Chat, `{}`, 0},
	} {
		if got := liveContentOf(c.proto, []byte(c.body)); got != c.want {
			t.Errorf("%s: %s gave %d, want %d", c.name, c.body, got, c.want)
		}
	}
}

// A stream cut into writes of any size counts the same as written whole.
func TestContentCounterSurvivesSplitWrites(t *testing.T) {
	stream := string(liveChatEvent("hello")) + ": keepalive\n" + string(liveChatEvent(" wörld")) + "data: [DONE]\n\n"
	for _, size := range []int{1, 2, 3, 7, 13, len(stream)} {
		c := &liveContentCounter{proto: provider.Chat}
		for i := 0; i < len(stream); i += size {
			c.add([]byte(stream[i:min(i+size, len(stream))]))
		}
		c.flush()
		if c.total != 12 {
			t.Errorf("written in %d-byte pieces: %d content bytes, want 12", size, c.total)
		}
	}
	// a stream ending without its blank line still counts its last event
	c := &liveContentCounter{proto: provider.Chat}
	c.add([]byte(strings.TrimSuffix(string(liveChatEvent("abc")), "\n\n")))
	c.flush()
	if c.total != 3 {
		t.Errorf("a last event without its blank line: %d, want 3", c.total)
	}
}

// A line longer than liveLineMost is passed over, not held.
func TestContentCounterDropsAnEndlessLine(t *testing.T) {
	c := &liveContentCounter{proto: provider.Chat}
	c.add([]byte("data: \""))
	chunk := []byte(strings.Repeat("x", 64<<10))
	for i := 0; i < 2*liveLineMost/len(chunk); i++ {
		c.add(chunk)
	}
	if len(c.part) > liveLineMost {
		t.Fatalf("held %d bytes of one line", len(c.part))
	}
	c.add([]byte("\"\n\n"))
	c.add(liveChatEvent("ok"))
	c.flush()
	if c.total != 2 {
		t.Fatalf("after an endless line: %d content bytes, want 2", c.total)
	}
}

// The gateway's own requests are not counted, and every method is safe on
// the nil they get.
func TestLiveIsOptional(t *testing.T) {
	if l := liveBegin(nil, "m", provider.Chat); l != nil {
		t.Fatal("a request not in flight was counted")
	}
	var live *liveRow
	live.observe([]byte("x"))
	live.routed("p", "m")
	live.finish(true, 0)
	if liveOfInflight(nil) != nil || liveOfInflight(&inflight{}) != nil {
		t.Fatal("a request with no counter has one")
	}
	f := &inflight{}
	if l := liveBegin(f, "m", provider.Chat); liveOfInflight(f) != l {
		t.Fatal("the counter begun isn't the request's")
	}
}
