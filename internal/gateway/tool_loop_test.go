package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// countingVendor is a Chat vendor that answers every request with a word,
// streamed or whole as asked, and counts the requests it got, keeping
// the last one's body.
type countingVendor struct {
	asked atomic.Int64
	last  atomic.Pointer[string]
}

func (v *countingVendor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	got := string(body)
	v.last.Store(&got)
	v.asked.Add(1)
	if strings.Contains(string(body), `"stream":true`) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"id":"c1","object":"chat.completion.chunk","model":"deepseek-v4-pro","choices":[{"index":0,"delta":{"role":"assistant","content":"read it"}}]}`+"\n\n")
		io.WriteString(w, `data: {"id":"c1","object":"chat.completion.chunk","model":"deepseek-v4-pro","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, `{"id":"c1","object":"chat.completion","model":"deepseek-v4-pro","choices":[{"index":0,"message":{"role":"assistant","content":"read it"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}`)
}

// toolLoopOn is a gateway whose provider wb serves deepseek-v4-pro from v.
func toolLoopOn(t *testing.T, v *countingVendor) string {
	t.Helper()
	fresh(t)
	vendor := httptest.NewServer(v)
	t.Cleanup(vendor.Close)
	if err := provider.Save(provider.Provider{ID: "wb", Name: "WorkBuddy", Key: "k", Chat: vendor.URL + "/v1", Models: []string{"deepseek-v4-pro"}}); err != nil {
		t.Fatal(err)
	}
	gw := httptest.NewServer(New().Handler())
	t.Cleanup(gw.Close)
	return gw.URL
}

// codexRead is the reporter's turn: Codex Desktop's exec_command reading
// the same code, its output's wall time and chunk id differing each run.
func codexRead(i int) (args, result string) {
	return `{"cmd":"sed -n 1,200p src/parser.rs","workdir":"/Users/audie/code/app"}`,
		fmt.Sprintf("Chunk ID: %06x\nWall time: 0.0%d1 seconds\nProcess exited with code 0\nOriginal token count: 41\nOutput:\npub fn parse(s: &str) -> Ast {\n    todo!()\n}\n", 0xa1b2c3+i, i%9)
}

// pollJob is a poll whose answer moves: the same call, a new result.
func pollJob(i int) (args, result string) {
	return `{"cmd":"gh run view 123 --json status"}`, fmt.Sprintf(`{"status":"in_progress","steps_done":%d}`, i)
}

type exchangeOfTurn func(i int) (args, result string)

// toolTurns is a request of from's API holding n turns of tool use made
// by turn, after the user's ask, then tail (raw messages of that API).
func toolTurns(from provider.Protocol, n int, turn exchangeOfTurn, stream bool, tail ...string) string {
	var items []string
	switch from {
	case provider.Responses:
		items = append(items, `{"type":"message","role":"user","content":[{"type":"input_text","text":"why does parse panic?"}]}`)
		for i := range n {
			args, result := turn(i)
			items = append(items,
				fmt.Sprintf(`{"type":"reasoning","summary":[{"type":"summary_text","text":"Reading parser %d"}]}`, i),
				fmt.Sprintf(`{"type":"function_call","name":"exec_command","arguments":%q,"call_id":"call_%d"}`, args, i),
				fmt.Sprintf(`{"type":"function_call_output","call_id":"call_%d","output":%q}`, i, result))
		}
		items = append(items, tail...)
		return fmt.Sprintf(`{"model":"wb/deepseek-v4-pro","stream":%t,"store":false,"instructions":"You are Codex.","tools":[{"type":"function","name":"exec_command","parameters":{"type":"object","properties":{"cmd":{"type":"string"}}}}],"input":[%s]}`, stream, strings.Join(items, ","))
	case provider.Chat:
		items = append(items, `{"role":"user","content":"why does parse panic?"}`)
		for i := range n {
			args, result := turn(i)
			items = append(items,
				fmt.Sprintf(`{"role":"assistant","content":null,"tool_calls":[{"id":"call_%d","type":"function","function":{"name":"exec_command","arguments":%q}}]}`, i, args),
				fmt.Sprintf(`{"role":"tool","tool_call_id":"call_%d","content":%q}`, i, result))
		}
		items = append(items, tail...)
		return fmt.Sprintf(`{"model":"wb/deepseek-v4-pro","stream":%t,"tools":[{"type":"function","function":{"name":"exec_command","parameters":{"type":"object"}}}],"messages":[%s]}`, stream, strings.Join(items, ","))
	case provider.Anthropic:
		items = append(items, `{"role":"user","content":"why does parse panic?"}`)
		for i := range n {
			args, result := turn(i)
			items = append(items,
				fmt.Sprintf(`{"role":"assistant","content":[{"type":"text","text":"Let me look again."},{"type":"tool_use","id":"toolu_%d","name":"Bash","input":%s}]}`, i, args),
				fmt.Sprintf(`{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_%d","content":%q}]}`, i, result))
		}
		items = append(items, tail...)
		return fmt.Sprintf(`{"model":"wb/deepseek-v4-pro","max_tokens":8000,"stream":%t,"tools":[{"name":"Bash","input_schema":{"type":"object"}}],"messages":[%s]}`, stream, strings.Join(items, ","))
	}
	// Gemini
	items = append(items, `{"role":"user","parts":[{"text":"why does parse panic?"}]}`)
	for i := range n {
		args, result := turn(i)
		items = append(items,
			fmt.Sprintf(`{"role":"model","parts":[{"functionCall":{"name":"run_shell_command","args":%s}}]}`, args),
			fmt.Sprintf(`{"role":"user","parts":[{"functionResponse":{"name":"run_shell_command","response":{"output":%q}}}]}`, result))
	}
	items = append(items, tail...)
	return fmt.Sprintf(`{"tools":[{"functionDeclarations":[{"name":"run_shell_command","parameters":{"type":"object"}}]}],"contents":[%s]}`, strings.Join(items, ","))
}

func askAgent(t *testing.T, url, body string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("session_id", "01a15199-593c-77d1-9913-ce0e1efd48e8")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		t.Fatalf("status %d: %s", res.StatusCode, b)
	}
	return string(b)
}

// The line goes where each API keeps a result's text, whatever form the
// agent wrote it in, and nothing else of the body changes. A result that
// takes no text stops the loop as it did before the model was told.
func TestToolLoopLineOnEachResultsForm(t *testing.T) {
	const note = "NOTE"
	for _, c := range []struct {
		name string
		from provider.Protocol
		body string
		want string // the newest result as written again; "" none
	}{
		{"responses string", provider.Responses,
			`{"input":[{"type":"function_call","call_id":"a","name":"x","arguments":"{}"},{"type":"function_call_output","call_id":"a","output":"one"},{"type":"function_call","call_id":"b","name":"x","arguments":"{}"},{"type":"function_call_output","call_id":"b","output":"two <b> & \"q\""}],"stream":true}`,
			`{"call_id":"b","output":"two <b> & \"q\"\n\nNOTE","type":"function_call_output"}`},
		{"responses parts", provider.Responses,
			`{"input":[{"type":"custom_tool_call_output","call_id":"b","output":[{"type":"input_text","text":"two"}]}]}`,
			`{"call_id":"b","output":[{"type":"input_text","text":"two"},{"type":"input_text","text":"NOTE"}],"type":"custom_tool_call_output"}`},
		{"responses screenshot", provider.Responses,
			`{"input":[{"type":"computer_call_output","call_id":"b","output":{"type":"computer_screenshot","image_url":"data:"}}]}`, ""},
		{"responses output not text", provider.Responses,
			`{"input":[{"type":"function_call_output","call_id":"b","output":{"ok":true}}]}`, ""},
		{"chat string", provider.Chat,
			`{"messages":[{"role":"tool","tool_call_id":"a","content":"one"},{"role":"tool","tool_call_id":"b","content":"two"},{"role":"user","content":"<reminder>"}]}`,
			`{"content":"two\n\nNOTE","role":"tool","tool_call_id":"b"}`},
		{"chat parts", provider.Chat,
			`{"messages":[{"role":"tool","tool_call_id":"b","content":[{"type":"text","text":"two"}]}]}`,
			`{"content":[{"type":"text","text":"two"},{"type":"text","text":"NOTE"}],"role":"tool","tool_call_id":"b"}`},
		{"chat empty", provider.Chat,
			`{"messages":[{"role":"tool","tool_call_id":"b","content":""}]}`,
			`{"content":"NOTE","role":"tool","tool_call_id":"b"}`},
		{"anthropic string", provider.Anthropic,
			`{"messages":[{"role":"user","content":[{"type":"tool_result","tool_use_id":"a","content":"one"},{"type":"tool_result","tool_use_id":"b","content":"two","is_error":true,"cache_control":{"type":"ephemeral"}},{"type":"text","text":"<system-reminder>x</system-reminder>"}]}]}`,
			`{"cache_control":{"type":"ephemeral"},"content":"two\n\nNOTE","is_error":true,"tool_use_id":"b","type":"tool_result"}`},
		{"anthropic blocks", provider.Anthropic,
			`{"messages":[{"role":"user","content":[{"type":"tool_result","tool_use_id":"b","content":[{"type":"text","text":"two"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"iVBO"}}]}]}]}`,
			`{"content":[{"type":"text","text":"two"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"iVBO"}},{"type":"text","text":"NOTE"}],"tool_use_id":"b","type":"tool_result"}`},
		{"anthropic none", provider.Anthropic,
			`{"messages":[{"role":"user","content":[{"type":"tool_result","tool_use_id":"b"}]}]}`,
			`{"content":"NOTE","tool_use_id":"b","type":"tool_result"}`},
		{"gemini output", provider.Gemini,
			`{"contents":[{"role":"user","parts":[{"functionResponse":{"name":"a","response":{"output":"one"}}},{"functionResponse":{"name":"b","response":{"output":"two"}}}]}]}`,
			`{"name":"b","response":{"output":"two\n\nNOTE"}}`},
		{"gemini other", provider.Gemini,
			`{"contents":[{"role":"user","parts":[{"function_response":{"name":"b","response":{"result":{"n":1}}}}]}]}`,
			`{"name":"b","response":{"note":"NOTE","result":{"n":1}}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok := nudged(c.from, []byte(c.body), note)
			if c.want == "" {
				if ok || string(got) != c.body {
					t.Fatalf("a result that takes no text was written: %s", got)
				}
				return
			}
			if !ok {
				t.Fatal("no line added")
			}
			if !json.Valid(got) {
				t.Fatalf("not JSON: %s", got)
			}
			// the body is as it came but for the newest result
			i := 0
			for i < len(c.body) && i < len(got) && c.body[i] == got[i] {
				i++
			}
			j := 0
			for j < len(c.body)-i && j < len(got)-i && c.body[len(c.body)-1-j] == got[len(got)-1-j] {
				j++
			}
			was, is := c.body[i:len(c.body)-j], string(got[i:len(got)-j])
			if !strings.Contains(c.want, is) || strings.Count(string(got), note) != 1 {
				t.Fatalf("written again: %q for %q\nbody %s", is, was, got)
			}
			var w, g any
			json.Unmarshal([]byte(c.want), &w)
			at := strings.Index(string(got), c.want[:2])
			_ = at
			if !strings.Contains(string(got), c.want) {
				t.Fatalf("the newest result is not %s:\n%s", c.want, got)
			}
			_ = g
		})
	}
}

// What tells one exchange from another: the call's name and arguments
// (whatever their keys' order), its result less what Codex writes of the
// run, and whether it failed; never the call's id.
func TestToolLoopSums(t *testing.T) {
	call := func(id, name, args string) Part {
		return Part{Kind: ToolCall, ID: id, Name: name, Args: json.RawMessage(args)}
	}
	result := func(id, text string) Part { return Part{Kind: ToolResult, CallID: id, Text: text} }
	sum := func(c, r Part) uint64 {
		e, ok := exchangeOf([]Part{c}, []Part{r})
		if !ok {
			t.Fatal("no exchange")
		}
		return e.sum
	}
	base := sum(call("a", "read", `{"path":"x","limit":2}`), result("a", "Wall time: 0.0246 seconds\nOutput:\nfn x()"))
	same := []uint64{
		sum(call("b", "read", `{"limit":2, "path":"x"}`), result("b", "Wall time: 1.5 seconds\nOutput:\nfn x()")),
	}
	differ := []uint64{
		sum(call("c", "read", `{"path":"y","limit":2}`), result("c", "Wall time: 0.0246 seconds\nOutput:\nfn x()")),
		sum(call("d", "grep", `{"path":"x","limit":2}`), result("d", "Wall time: 0.0246 seconds\nOutput:\nfn x()")),
		sum(call("e", "read", `{"path":"x","limit":2}`), result("e", "Wall time: 0.0246 seconds\nOutput:\nfn y()")),
		sum(call("f", "read", `{"path":"x","limit":2}`), Part{Kind: ToolResult, CallID: "f", Text: "Wall time: 0.0246 seconds\nOutput:\nfn x()", IsError: true}),
	}
	for i, s := range same {
		if s != base {
			t.Errorf("same exchange %d summed apart", i)
		}
	}
	for i, s := range differ {
		if s == base {
			t.Errorf("different exchange %d summed the same", i)
		}
	}
	// a turn with no call, or no result, is no exchange
	if _, ok := exchangeOf([]Part{{Kind: Text, Text: "done"}}, []Part{result("a", "x")}); ok {
		t.Error("a turn with no call is an exchange")
	}
	if _, ok := exchangeOf([]Part{call("a", "read", `{}`)}, []Part{{Kind: Text, Text: "stop"}}); ok {
		t.Error("a turn with no result is an exchange")
	}
}

// The guard reads every agent turn with results enough: a long Codex
// conversation, ~1.5MB of 400 reads, costs it one parse.
func BenchmarkToolLoopCheck(b *testing.B) {
	big := strings.Repeat("let x = 1;\n", 300)
	body := []byte(toolTurns(provider.Responses, 400, func(i int) (string, string) {
		return fmt.Sprintf(`{"cmd":"sed -n %d,200p src/f.rs"}`, i), big
	}, true))
	b.SetBytes(int64(len(body)))
	for b.Loop() {
		if !mayLoop(provider.Responses, body) {
			b.Fatal("no results")
		}
		req, err := parse(provider.Responses, tailOf(provider.Responses, body))
		if err != nil {
			b.Fatal(err)
		}
		if _, ok := toolLoopOf(req.Messages); ok {
			b.Fatal("a loop")
		}
	}
}

// The conversation's tail is read where it sits in the body: GetBytes
// copied the whole input list to find the last items, 45 MiB of a Codex
// turn on every request (#4004).
func TestTailOfReadsInPlace(t *testing.T) {
	item := `{"type":"function_call_output","call_id":"c%d","output":"` + strings.Repeat("o", 20<<10) + `"}`
	items := make([]string, 200)
	for i := range items {
		items[i] = fmt.Sprintf(item, i)
	}
	body := []byte(`{"model":"m","input":[` + strings.Join(items, ",") + `],"stream":true}`)
	var tail []byte
	n := allocated(func() { tail = tailOf(provider.Responses, body) })
	want := `{"model":"m","input":[` + strings.Join(items[len(items)-tailItems:], ",") + `],"stream":true}`
	if string(tail) != want {
		t.Fatalf("tail is %.200s…", tail)
	}
	if n > uint64(len(want))+uint64(len(body))/4 {
		t.Fatalf("%d bytes allocated for a %d byte tail of a %d byte body", n, len(want), len(body))
	}
}

// A wait asked again with the same arguments gets the same answer by
// design (xiaozhi09400: clock__sleep {"duration_ms":60000} while CI ran).
// Any other call, however it is named, is still a loop.
func TestToolLoopLetsWaitsBy(t *testing.T) {
	loopOf := func(name, args string) bool {
		var msgs []Message
		for i := range toolLoopRepeats + 2 {
			id := fmt.Sprintf("call_%d", i)
			msgs = append(msgs,
				Message{Role: "assistant", Parts: []Part{{Kind: ToolCall, ID: id, Name: name, Args: json.RawMessage(args)}}},
				Message{Role: "user", Parts: []Part{{Kind: ToolResult, CallID: id, Text: "ok"}}})
		}
		_, ok := toolLoopOf(msgs)
		return ok
	}
	for _, c := range []struct{ name, args string }{
		{"clock__sleep", `{"duration_ms":60000}`},
		{"mcp__clock__sleep", `{"duration_ms":60000}`},
		{"clock.sleep", `{}`},
		{"wait_for_ci", `{"run":"123"}`},
		{"waitForBuild", `{"id":"b1"}`},
		{"delay", `{"ms":500}`},
		{"pause", `{}`},
		{"timer__start", `{"seconds":30}`},
	} {
		if loopOf(c.name, c.args) {
			t.Errorf("%s %s was stopped as a loop", c.name, c.args)
		}
	}
	for _, c := range []struct{ name, args string }{
		{"exec_command", `{"cmd":"sed -n 1,200p src/parser.rs"}`},
		{"wait__read_file", `{"path":"a.rs"}`}, // a server named wait
		{"clock__now", `{"tz":"UTC"}`},
		{"timer__start", `{"seconds":30,"label":"x"}`},
	} {
		if !loopOf(c.name, c.args) {
			t.Errorf("%s %s was let by as a wait", c.name, c.args)
		}
	}
}
