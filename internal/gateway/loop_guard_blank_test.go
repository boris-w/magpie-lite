package gateway

import (
	"encoding/json"
	"strings"
	"testing"
)

// codemodeStart is how the reporter's calls began (我只会玩单机 on
// Discord): Pi's codemode tool, a few lines of JavaScript, and then blank
// space and nothing else, spaces in runs with a newline or a tab now and
// then, 2 to 3 million characters of it.
const codemodeStart = "const files = await tools.read({ path: \"src/index.ts\" });\nreturn files;\n"

// blankPiece is a piece of the blank space the reporter's calls ran on in:
// spaces, then a tab or a newline.
func blankPiece(i int) string {
	s := strings.Repeat(" ", 1+i%23)
	if i%5 == 0 {
		return s + "\n"
	}
	if i%7 == 0 {
		return s + "\t"
	}
	return s
}

// blankEvents are one protocol's events for a piece of a call's arguments:
// the function's JSON text, or a custom tool's input as written.
var blankEvents = map[string]func(piece string) string{
	"responses function": func(p string) string {
		b, _ := json.Marshal(p)
		return `event: response.function_call_arguments.delta` + "\n" + `data: {"type":"response.function_call_arguments.delta","item_id":"fc_1","output_index":1,"delta":` + string(b) + `,"obfuscation":""}` + "\n\n"
	},
	"responses custom": func(p string) string {
		b, _ := json.Marshal(p)
		return `event: response.custom_tool_call_input.delta` + "\n" + `data: {"type":"response.custom_tool_call_input.delta","item_id":"ctc_1","output_index":1,"delta":` + string(b) + `}` + "\n\n"
	},
	"anthropic": func(p string) string {
		b, _ := json.Marshal(p)
		return `event: content_block_delta` + "\n" + `data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":` + string(b) + `}}` + "\n\n"
	},
	"chat": func(p string) string {
		b, _ := json.Marshal(p)
		return `data: {"id":"c1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":` + string(b) + `}}]}}]}` + "\n\n"
	},
}

// jsonArgs says whether a protocol's arguments are JSON text, where the
// code is a JSON string and its newlines and tabs are escapes.
func jsonArgs(name string) bool { return name != "responses custom" }

// argsText is the arguments a call of the protocol name writes for code:
// the code as a JSON string member, or the code itself.
func argsText(name, code string) string {
	if !jsonArgs(name) {
		return code
	}
	b, _ := json.Marshal(code)
	return `{"code":` + strings.TrimSuffix(string(b), `"`)
}

// A tool call whose arguments run on in blank space is found on every
// protocol, as JSON text (the blank space escaped in a string or between
// its tokens) or as a custom tool's input, once argsBlankMost of it has
// come and not before.
func TestLoopGuardFindsBlankArguments(t *testing.T) {
	for name, ev := range blankEvents {
		for _, outside := range []bool{false, true} {
			if outside && !jsonArgs(name) {
				continue
			}
			g := &loopGuard{}
			lead := argsText(name, codemodeStart)
			if outside {
				// blank space between the JSON's tokens, as a decoder
				// held to a schema can let a model write
				lead = `{"code":` + mustJSONString(codemodeStart)
			}
			if _, ok := g.feed([]byte(ev(lead))); ok {
				t.Fatalf("%s: the code alone tripped the guard", name)
			}
			blank := 0
			var trip loopTrip
			var found bool
			for i := 0; blank < 4*argsBlankMost; i++ {
				p := blankPiece(i)
				blank += len(p)
				code := p
				if jsonArgs(name) && !outside {
					b, _ := json.Marshal(p)
					code = string(b[1 : len(b)-1]) // inside the string: escaped
				}
				if trip, found = g.feed([]byte(ev(code))); found {
					break
				}
			}
			if !found {
				t.Fatalf("%s (outside a string %v): %d characters of blank space not found", name, outside, blank)
			}
			if !trip.blank || trip.reasoning || trip.window < argsBlankMost || blank < argsBlankMost-1 || blank > argsBlankMost+64 {
				t.Fatalf("%s (outside a string %v): trip %+v after %d blank characters", name, outside, trip, blank)
			}
		}
	}
}

func mustJSONString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// What tool calls really write is never taken for it: code indented
// deep, a file of blank lines, a line of spaces as long as a call has
// on record, and backslashes, an escaped one before an n ("\\n", a
// backslash and a letter, not a newline) or alone, any number of times.
// Nor is blank space in a reply's text or reasoning, which isn't a call's.
func TestLoopGuardLeavesRealArgumentsAlone(t *testing.T) {
	cases := map[string]string{
		"indented code": strings.Repeat(strings.Repeat("\t", 12)+"x := f(y)\n", 4000),
		"blank lines":   "header\n" + strings.Repeat("\n", argsBlankMost/2) + "footer",
		"spaces":        strings.Repeat(strings.Repeat(" ", 189)+"|", 400),
		"escaped n":     strings.Repeat(`\n`, argsBlankMost),
		"backslashes":   strings.Repeat(`\`, 2*argsBlankMost),
		"just under":    strings.Repeat(" ", argsBlankMost-1) + "x" + strings.Repeat(" ", argsBlankMost-1),
	}
	for name, ev := range blankEvents {
		for what, code := range cases {
			g := &loopGuard{}
			for _, p := range pieces(argsText(name, code), 11) {
				if trip, ok := g.feed([]byte(ev(p))); ok {
					t.Fatalf("%s, %s: tripped %+v", name, what, trip)
				}
			}
		}
	}
	for _, field := range []string{"content", "reasoning_content"} {
		g := &loopGuard{}
		for i := 0; i < 2*argsBlankMost/8; i++ {
			if trip, ok := g.feed([]byte(chatEvent(field, "        "))); ok {
				t.Fatalf("blank %s read as a call's: %+v", field, trip)
			}
		}
	}
}

// The notice is told apart from an upstream's error in every language, as
// the other loop notices are.
func TestBlankNoticeIsTheGuards(t *testing.T) {
	for lang := range loopNotices {
		msg := loopTrip{blank: true, window: argsBlankMost}.message(lang)
		if !loopGuardMessage(msg) {
			t.Fatalf("%s: %q not taken for the guard's", lang, msg)
		}
		if strings.Contains(msg, "%!") || !strings.Contains(msg, "32768") {
			t.Fatalf("%s: %q", lang, msg)
		}
	}
}
