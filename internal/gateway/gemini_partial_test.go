package gateway

import (
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

func TestGeminiPartialArguments(t *testing.T) {
	decode := decoder(provider.Gemini)
	var starts int
	var args, stop string
	for _, chunk := range []string{
		`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"write","partialArgs":[{"jsonPath":"$.items[0].label","stringValue":"A","willContinue":true}],"willContinue":true}}]}}]}`,
		`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"write","partialArgs":[{"jsonPath":"$.items[0].label","stringValue":"B"},{"jsonPath":"$.items[0].value","numberValue":0},{"jsonPath":"$.items[1].label","stringValue":""}],"willContinue":true}}]}}]}`,
		`{"candidates":[{"content":{"parts":[{"functionCall":{"partialArgs":[{"jsonPath":"$.items[1].value","nullValue":"NULL_VALUE"},{"jsonPath":"$.flags[0]","boolValue":false},{"jsonPath":"$.flags[1]","boolValue":true},{"jsonPath":"$.total","numberValue":9007199254740993}]}}]},"finishReason":"STOP"}]}`,
	} {
		before := len(args)
		err := decode(chunk, func(e Event) {
			switch e.Kind {
			case KToolStart:
				starts++
			case KToolArgs:
				args += e.Text
			case KStop:
				stop = e.Stop
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(args) == before {
			t.Fatal("no argument delta before the next chunk")
		}
	}
	const want = `{"items":[{"label":"AB","value":0},{"label":"","value":null}],"flags":[false,true],"total":9007199254740993}`
	if starts != 1 || stop != "tool" || args != want {
		t.Errorf("%d starts, stop %q, args %s", starts, stop, args)
	}
}

// Relays can serialize an unused field with its default value. The
// response still has just one set of arguments.
func TestGeminiPartialArgumentsEmptyFields(t *testing.T) {
	for _, fields := range []string{
		`"args":{"content":"ok"},"partialArgs":null`,
		`"args":{"content":"ok"},"partialArgs":[]`,
		`"args":null,"partialArgs":[{"jsonPath":"$.content","stringValue":"ok"}]`,
		`"args":{},"partialArgs":[{"jsonPath":"$.content","stringValue":"ok"}]`,
		`"args":{ },"partialArgs":[{"jsonPath":"$.content","stringValue":"ok"}]`,
	} {
		var args string
		err := decoder(provider.Gemini)(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"write",`+fields+`}}]},"finishReason":"STOP"}]}`, func(e Event) {
			if e.Kind == KToolArgs {
				args += e.Text
			}
		})
		if err != nil || args != `{"content":"ok"}` {
			t.Errorf("%s yielded %s, %v", fields, args, err)
		}
	}
}

func TestGeminiPartialArgumentsCutShort(t *testing.T) {
	for _, tail := range []string{
		`{"candidates":[{"finishReason":"STOP"}]}`,
		`{"candidates":[{"content":{"parts":[{"functionCall":{}}]},"finishReason":"STOP"}]}`,
		`{"candidates":[{"content":{"parts":[{"functionCall":{"partialArgs":[{"jsonPath":"$.other","stringValue":"B"}]}}]},"finishReason":"STOP"}]}`,
	} {
		decode := decoder(provider.Gemini)
		emit := func(e Event) {
			if e.Kind == KStop && e.Stop == "tool" {
				t.Error("unfinished call offered as complete")
			}
		}
		if err := decode(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"write","partialArgs":[{"jsonPath":"$.content","stringValue":"A","willContinue":true}],"willContinue":true}}]}}]}`, emit); err != nil {
			t.Fatal(err)
		}
		if err := decode(tail, emit); err == nil {
			t.Errorf("accepted a truncated argument before %s", tail)
		}
	}
}

func TestGeminiPartialInvalidPaths(t *testing.T) {
	// A gap, a repeated key or a different type of container would
	// silently change the arguments a tool receives.
	for _, args := range []string{
		`{"jsonPath":"$.ids[1]","numberValue":1}`,
		`{"jsonPath":"$.a","numberValue":1},{"jsonPath":"$.b","numberValue":2},{"jsonPath":"$.a","numberValue":3}`,
		`{"jsonPath":"$.a[0]","numberValue":1},{"jsonPath":"$.a.field","numberValue":2}`,
		`{"jsonPath":"$.a","numberValue":1,"stringValue":"2"}`,
	} {
		decode := decoder(provider.Gemini)
		if err := decode(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"write","partialArgs":[`+args+`]}}]},"finishReason":"STOP"}]}`, func(Event) {}); err == nil {
			t.Errorf("accepted invalid partial arguments: %s", args)
		}
	}
}

func TestGeminiPartialArgumentsBracketPath(t *testing.T) {
	var args string
	decode := decoder(provider.Gemini)
	for _, chunk := range []string{
		`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"write","partialArgs":[{"jsonPath":"$['file.name']","stringValue":"a.txt"},{"jsonPath":"$.meta['[0]']","stringValue":"x","willContinue":true}],"willContinue":true}}]}}]}`,
		`{"candidates":[{"content":{"parts":[{"functionCall":{"partialArgs":[{"jsonPath":"$.meta['[0]']","stringValue":"y"}]}}]},"finishReason":"STOP"}]}`,
	} {
		if err := decode(chunk, func(e Event) {
			if e.Kind == KToolArgs {
				args += e.Text
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	const want = `{"file.name":"a.txt","meta":{"[0]":"xy"}}`
	if args != want {
		t.Errorf("args = %s, want %s", args, want)
	}
}
