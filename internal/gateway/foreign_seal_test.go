package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// xaiUndecryptable is what xAI answers — a Grok API key or a SuperGrok
// account alike — for reasoning another account or vendor sealed.
const xaiUndecryptable = "Could not decrypt the provided encrypted_content. Ensure the value is the unmodified encrypted_content from a previous response."

// sealer is a Grok-like Responses upstream: it seals its reasoning as
// "sealed-by-<name>" and can read only its own.
type sealer struct {
	name      string
	down      bool   // answering 429, for the conversation to move on
	stream    bool   // refusing in the stream (response.failed), not as a 400
	errJSON   string // refusing as a 400 with this body, not xAI's words
	errStream string // refusing in a 200 response.failed event as api_error
	mu        sync.Mutex
	got       [][]string // the sealed reasoning each request carried
}

func (s *sealer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	var q struct {
		Input []sealedItem `json:"input"`
	}
	json.Unmarshal(b, &q)
	var got []string
	foreign := false
	for _, it := range q.Input {
		if it.Type == "reasoning" {
			got = append(got, it.Enc)
			foreign = foreign || it.Enc != "sealed-by-"+s.name
		}
	}
	s.mu.Lock()
	s.got = append(s.got, got)
	s.mu.Unlock()
	switch {
	case s.down:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(429)
		io.WriteString(w, `{"error":{"message":"slow down"}}`)
		return
	case foreign && s.errStream != "":
		w.Header().Set("Content-Type", "text/event-stream")
		msg, _ := json.Marshal(s.errStream)
		io.WriteString(w, sse(
			`data: {"type":"response.created","response":{"id":"r-refused","model":"m"}}`,
			`data: {"type":"response.failed","response":{"id":"r-refused","status":"failed","error":{"type":"api_error","message":`+string(msg)+`}}}`))
		return
	case foreign && !s.stream:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(400)
		if s.errJSON != "" {
			io.WriteString(w, s.errJSON)
			return
		}
		io.WriteString(w, `{"code":"Client specified an invalid argument","error":"`+xaiUndecryptable+`"}`)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	if foreign {
		io.WriteString(w, sse(
			`data: {"type":"response.created","response":{"id":"r0","model":"grok-4"}}`,
			`data: {"type":"response.failed","response":{"id":"r0","error":{"code":"invalid_request_error","message":"`+xaiUndecryptable+`"}}}`))
		return
	}
	io.WriteString(w, sse(
		`data: {"type":"response.created","response":{"id":"r1","model":"grok-4"}}`,
		`data: {"type":"response.output_item.done","output_index":0,"item":{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"sealed-by-`+s.name+`"}}`,
		`data: {"type":"response.output_text.delta","delta":"from `+s.name+`"}`,
		`data: {"type":"response.completed","response":{"id":"r1","usage":{"input_tokens":7,"output_tokens":1}}}`))
}

func (s *sealer) sent() [][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.got
	s.got = nil
	return out
}

// Switching a Codex conversation between two Grok accounts of a routing
// group mid-way (waroy): the second can't decrypt the first's sealed
// reasoning. It's asked again without it, and later turns leave out what
// it refused while its own sealed reasoning still goes along.
func TestForeignSealAcrossGroupMembers(t *testing.T) {
	for _, inStream := range []bool{false, true} {
		fresh(t)
		refusedSeals.Lock()
		refusedSeals.m = map[string]sealsRefused{}
		refusedSeals.Unlock()
		a, b := &sealer{name: "a"}, &sealer{name: "b", stream: inStream}
		for _, u := range []struct {
			id string
			h  http.Handler
		}{{"grok1", a}, {"grok2", b}} {
			up := httptest.NewServer(u.h)
			t.Cleanup(up.Close)
			if err := provider.Save(provider.Provider{ID: u.id, Name: "Grok (SuperGrok)", Key: "k-" + u.id, Models: []string{"grok-4"}, Responses: up.URL + "/v1"}); err != nil {
				t.Fatal(err)
			}
		}
		if err := provider.SaveGroup(provider.Group{Name: "Grok", Members: []string{"grok1/grok-4", "grok2/grok-4"}, Routing: provider.Ordered}); err != nil {
			t.Fatal(err)
		}
		s := New()
		turn := func(items ...string) (int, string) {
			t.Helper()
			in := `{"type":"message","role":"user","content":[{"type":"input_text","text":"count the lines"}]}`
			for _, it := range items {
				in += "," + it
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(`{"model":"group/grok","stream":true,"input":[`+in+`]}`))
			req.Header.Set("session_id", "thread-1")
			s.Handler().ServeHTTP(rec, req)
			return rec.Code, rec.Body.String()
		}
		reasoning := func(by string) string {
			return `{"type":"reasoning","id":"rs_` + by + `","summary":[],"encrypted_content":"sealed-by-` + by + `"}`
		}
		call := func(id string) string {
			return `{"type":"function_call","call_id":"` + id + `","name":"shell","arguments":"{}"},{"type":"function_call_output","call_id":"` + id + `","output":"ok"}`
		}

		// a answers, and reads back what it sealed
		if code, body := turn(); code != 200 || !strings.Contains(body, "from a") {
			t.Fatalf("stream=%v first: %d %s", inStream, code, body)
		}
		if code, body := turn(reasoning("a"), call("c1")); code != 200 || !strings.Contains(body, "from a") {
			t.Fatalf("stream=%v second: %d %s", inStream, code, body)
		}
		if got := a.sent(); len(got) != 2 || strings.Join(got[1], ",") != "sealed-by-a" {
			t.Fatalf("stream=%v a was sent %q", inStream, got)
		}

		// a goes down: b takes the conversation over, without a's seal
		a.down = true
		code, body := turn(reasoning("a"), call("c1"), reasoning("a"), call("c2"))
		if code != 200 || !strings.Contains(body, "from b") {
			t.Fatalf("stream=%v after the switch: %d %s", inStream, code, body)
		}
		if got := b.sent(); len(got) != 2 || len(got[0]) != 2 || len(got[1]) != 0 {
			t.Fatalf("stream=%v b was sent %q", inStream, got)
		}

		// the next turn doesn't hit it again: a's seal is left out up front,
		// b's own goes along
		code, body = turn(reasoning("a"), call("c1"), reasoning("a"), call("c2"), reasoning("b"), call("c3"))
		if code != 200 || !strings.Contains(body, "from b") {
			t.Fatalf("stream=%v next turn: %d %s", inStream, code, body)
		}
		if got := b.sent(); len(got) != 1 || strings.Join(got[0], ",") != "sealed-by-b" {
			t.Fatalf("stream=%v b was then sent %q", inStream, got)
		}
		a.sent()
	}
}

// Each vendor's words for reasoning it can't read are known; a request
// at fault some other way is not taken for one.
func TestForeignReasoningWords(t *testing.T) {
	for _, m := range []string{
		xaiUndecryptable,
		`{"error":{"message":"The encrypted content for item rs_1 could not be verified.","code":"invalid_encrypted_content"}}`,
		"Grok (SuperGrok): Could not decrypt the provided encrypted_content.",
		`{"error":{"message":"invalid encrypted summary","type":"invalid_request_error","param":null,"code":"validation_error"}}`,
		`{"error":{"message":"invalid encrypted reasoning","type":"invalid_request_error","param":null,"code":"validation_error"}}`,
		`{"error":{"message":"encrypted reasoning was created for a different account or provider","type":"invalid_request_error","param":null,"code":"validation_error"}}`,
		azureOtherResource,
		azureOtherResourceMasked,
		relayCompaction,
		"Could not decode the compaction blob. Ensure it is unmodified from the compact response.",
	} {
		if !foreignReasoning.MatchString(m) {
			t.Errorf("not matched: %s", m)
		}
	}
	for _, m := range []string{"Invalid value for reasoning.effort", "model not found", "could not parse the JSON body", "Could not decode the request body.", "The requested item was not found.", "The Azure OpenAI resource was not found.", "Access to the Azure OpenAI resource is denied."} {
		if foreignReasoning.MatchString(m) {
			t.Errorf("matched: %s", m)
		}
	}
}

// azureSummary is what a relay in front of an Azure OpenAI deployment
// passes back for reasoning another backend sealed (snowshadow): it says
// "invalid encrypted summary", not invalid_encrypted_content, and names
// no item.
const azureSummary = `{"error":{"message":"invalid encrypted summary","type":"invalid_request_error","param":null,"code":"validation_error"}}`

const azureOtherResource = `{"error":{"message":"The requested item was created under a different Azure OpenAI resource. Use the same resource that created the item to access it. [hub-] [trace_id=31cca053bbe31cf3e7c6fd32243c4fc0]","type":"invalid_request_error","param":"","code":null}}`
const azureOtherResourceMasked = "OpenAI Responses bad request: The requested item was created under a different *** OpenAI resource. Use the same resource that created the item to access it. [hub-] [trace_id=eb8b0379f524f78fdaab677503c815dd]"

// relayCompaction is what a key relay that proxies Grok passes back for
// the reasoning item Codex hands it with "content": null beside its
// encrypted_content (zminds #4412): xAI's own compaction-blob refusal,
// spelled by the relay in front of it. It names no item and says nothing
// of encrypted content at all.
const relayCompaction = `{"error":{"code":null,"message":"OpenCode Go: Could not decode the compaction blob. Ensure it is unmodified from the compact response.","param":null,"type":"invalid_request_error"}}`

// grokRelay is a relay-like Responses upstream that proxies Grok: a null
// content beside a sealed blob it refuses with the compaction-blob words
// (a null beside no blob goes by — the issue counted 99 such items pass),
// everything else it answers.
type grokRelay struct {
	mu  sync.Mutex
	got [][]string // the sealed reasoning each request carried
}

func (g *grokRelay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	var q struct {
		Input []struct {
			Type    string          `json:"type"`
			Content json.RawMessage `json:"content"`
			Enc     string          `json:"encrypted_content"`
		} `json:"input"`
	}
	json.Unmarshal(b, &q)
	var got []string
	refused := false
	for _, it := range q.Input {
		if it.Type != "reasoning" {
			continue
		}
		if it.Enc != "" {
			got = append(got, it.Enc)
			refused = refused || strings.TrimSpace(string(it.Content)) == "null"
		}
	}
	g.mu.Lock()
	g.got = append(g.got, got)
	g.mu.Unlock()
	if refused {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(400)
		io.WriteString(w, relayCompaction)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	io.WriteString(w, sse(
		`data: {"type":"response.created","response":{"id":"r1","model":"grok-4.7"}}`,
		`data: {"type":"response.output_text.delta","delta":"from relay"}`,
		`data: {"type":"response.completed","response":{"id":"r1","usage":{"input_tokens":7,"output_tokens":1}}}`))
}

func (g *grokRelay) sent() [][]string {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := g.got
	g.got = nil
	return out
}

// A Codex thread the ChatGPT backend served, resumed on a relay in front
// of an Azure deployment (snowshadow): the deployment can't read the
// reasoning the ChatGPT backend sealed and refuses it as "invalid
// encrypted summary". It's asked again without it, and the next turn
// leaves it out up front, instead of 400ing on every turn.
func TestForeignSealAzureSummary(t *testing.T) {
	fresh(t)
	refusedSeals.Lock()
	refusedSeals.m = map[string]sealsRefused{}
	refusedSeals.Unlock()
	az := &sealer{name: "azure", errJSON: azureSummary}
	up := httptest.NewServer(az)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "az1", Name: "Azure", Key: "k", Models: []string{"gpt-6.1-sol"}, Responses: up.URL + "/v1"}); err != nil {
		t.Fatal(err)
	}
	s := New()
	turn := func(items ...string) (int, string) {
		t.Helper()
		in := `{"type":"message","role":"user","content":[{"type":"input_text","text":"count the lines"}]}`
		for _, it := range items {
			in += "," + it
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(`{"model":"az1/gpt-6.1-sol","stream":true,"input":[`+in+`]}`))
		req.Header.Set("session_id", "thread-azure")
		s.Handler().ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	sealed := `{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"sealed-by-chatgpt"}`
	call := func(id string) string {
		return `{"type":"function_call","call_id":"` + id + `","name":"shell","arguments":"{}"},{"type":"function_call_output","call_id":"` + id + `","output":"ok"}`
	}

	// the seal the ChatGPT backend wrote is refused as an invalid
	// encrypted summary, and it's asked again without it
	if code, body := turn(sealed, call("c1")); code != 200 || !strings.Contains(body, "from azure") {
		t.Fatalf("first: %d %s", code, body)
	}
	if got := az.sent(); len(got) != 2 || len(got[0]) != 1 || len(got[1]) != 0 {
		t.Fatalf("first turn sent %q, want the seal once, then none", got)
	}
	// the next turn doesn't hit it again: it's left out up front
	if code, body := turn(sealed, call("c1")); code != 200 || !strings.Contains(body, "from azure") {
		t.Fatalf("next turn: %d %s", code, body)
	}
	if got := az.sent(); len(got) != 1 || len(got[0]) != 0 {
		t.Fatalf("next turn sent %q, want one request without the seal", got)
	}
}

// An Azure OpenAI resource refuses a history item another resource made,
// without naming encrypted content. Magpie should retry without that item
// and remember the refusal, including an api_error in a 200 SSE reply.
func TestForeignSealAzureOtherResource(t *testing.T) {
	for _, tc := range []struct {
		name, errJSON, errStream string
	}{
		{"json error", azureOtherResource, ""},
		{"masked stream api_error", "", azureOtherResourceMasked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fresh(t)
			refusedSeals.Lock()
			refusedSeals.m = map[string]sealsRefused{}
			refusedSeals.Unlock()
			az := &sealer{name: "azure", errJSON: tc.errJSON, errStream: tc.errStream}
			up := httptest.NewServer(az)
			t.Cleanup(up.Close)
			if err := provider.Save(provider.Provider{ID: "az1", Name: "Azure", Key: "k", Models: []string{"gpt-6.1-sol"}, Responses: up.URL + "/v1"}); err != nil {
				t.Fatal(err)
			}
			s := New()
			turn := func(items ...string) (int, string) {
				t.Helper()
				in := `{"type":"message","role":"user","content":[{"type":"input_text","text":"continue"}]}`
				for _, it := range items {
					in += "," + it
				}
				rec := httptest.NewRecorder()
				req := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(`{"model":"az1/gpt-6.1-sol","stream":true,"input":[`+in+`]}`))
				req.Header.Set("session_id", "thread-azure-resource")
				s.Handler().ServeHTTP(rec, req)
				return rec.Code, rec.Body.String()
			}
			sealed := `{"type":"reasoning","id":"rs_other_resource","summary":[],"encrypted_content":"sealed-by-other-resource"}`
			call := `{"type":"function_call","call_id":"call_1","name":"shell","arguments":"{}"},{"type":"function_call_output","call_id":"call_1","output":"ok"}`
			if code, body := turn(sealed, call); code != 200 || !strings.Contains(body, "from azure") {
				t.Fatalf("first turn: %d %s", code, body)
			}
			if got := az.sent(); len(got) != 2 || len(got[0]) != 1 || len(got[1]) != 0 {
				t.Fatalf("first turn sent %q, want the foreign seal once, then none", got)
			}
			if code, body := turn(sealed, call); code != 200 || !strings.Contains(body, "from azure") {
				t.Fatalf("next turn: %d %s", code, body)
			}
			if got := az.sent(); len(got) != 1 || len(got[0]) != 0 {
				t.Fatalf("next turn sent %q, want one request without the refused seal", got)
			}
		})
	}
}

// A Codex conversation that reaches a key relay that proxies Grok
// (zminds #4412): the relay is not api.x.ai, so the #3392 shaping
// (xaiBody's null-content removal) never runs on its requests, and the
// reasoning item Codex hands back — "content": null beside its
// encrypted_content — comes out as xAI's "Could not decode the
// compaction blob", a 400 that names no item and no encrypted content.
// It's asked again without the reasoning, and the next turn leaves the
// seal out up front, instead of 400ing on every turn with nothing
// retrying.
func TestForeignSealGrokRelayCompactionBlob(t *testing.T) {
	fresh(t)
	refusedSeals.Lock()
	refusedSeals.m = map[string]sealsRefused{}
	refusedSeals.Unlock()
	rel := &grokRelay{}
	up := httptest.NewServer(rel)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "relay1", Name: "OpenCode Go", Key: "k", Models: []string{"grok-4.7"}, Responses: up.URL + "/v1"}); err != nil {
		t.Fatal(err)
	}
	s := New()
	turn := func(items ...string) (int, string) {
		t.Helper()
		in := `{"type":"message","role":"user","content":[{"type":"input_text","text":"count the lines"}]}`
		for _, it := range items {
			in += "," + it
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(`{"model":"relay1/grok-4.7","stream":true,"input":[`+in+`]}`))
		req.Header.Set("session_id", "thread-relay")
		s.Handler().ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	// Codex's shape: the null content beside the seal (#4412's input[681])
	sealed := `{"type":"reasoning","id":"rs_1","summary":[],"content":null,"encrypted_content":"gAABsealed"}`
	call := func(id string) string {
		return `{"type":"function_call","call_id":"` + id + `","name":"shell","arguments":"{}"},{"type":"function_call_output","call_id":"` + id + `","output":"ok"}`
	}

	// the relay refuses the null content beside the blob, and it's asked
	// again without the reasoning
	if code, body := turn(sealed, call("c1")); code != 200 || !strings.Contains(body, "from relay") {
		t.Fatalf("first: %d %s", code, body)
	}
	if got := rel.sent(); len(got) != 2 || len(got[0]) != 1 || len(got[1]) != 0 {
		t.Fatalf("first turn sent %q, want the seal once, then none", got)
	}
	// the next turn doesn't hit it again: the seal is left out up front
	if code, body := turn(sealed, call("c1")); code != 200 || !strings.Contains(body, "from relay") {
		t.Fatalf("next turn: %d %s", code, body)
	}
	if got := rel.sent(); len(got) != 1 || len(got[0]) != 0 {
		t.Fatalf("next turn sent %q, want one request without the seal", got)
	}
}

// codexUser is the user's message in a Codex conversation.
func codexUser(text string) string {
	return `{"type":"message","role":"user","content":[{"type":"input_text","text":"` + text + `"}]}`
}

// What another account sealed is taken out with every other byte as it
// came: reasoning whole, and of a web search, a message and a call only
// their sealed copy, wherever it sits in the item. A compaction's seal
// stays for withoutCompaction. What was refused is left out of the
// conversation's later requests to who refused it, and only that.
func TestSealsTakenOutLeaveTheRest(t *testing.T) {
	fresh(t)
	in := `{"input":[` + codexUser("上海天气怎么样") + `,` +
		`{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"gAAAA-r1"},` +
		`{"encrypted_content":"gAAAA-w1","type":"web_search_call","id":"ws_1","status":"completed","action":{"type":"search","query":"上海天气"}},` +
		`{"type":"function_call","name":"shell","encrypted_content":"gAAAA-f1","arguments":"{\"cmd\":\"ls\"}","call_id":"c1"},` +
		`{"type":"function_call_output","call_id":"c1","output":"a.go"},` +
		`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"晴"}],"encrypted_content":"gAAAA-m1"},` +
		`{"type":"compaction","encrypted_content":"gAAAA-c1"},{"type":"context_compaction","encrypted_content":"gAAAA-x1"}],"model":"gpt-5.5","stream":true}`
	want := `{"input":[` + codexUser("上海天气怎么样") + `,` +
		`{"type":"web_search_call","id":"ws_1","status":"completed","action":{"type":"search","query":"上海天气"}},` +
		`{"type":"function_call","name":"shell","arguments":"{\"cmd\":\"ls\"}","call_id":"c1"},` +
		`{"type":"function_call_output","call_id":"c1","output":"a.go"},` +
		`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"晴"}]},` +
		`{"type":"compaction","encrypted_content":"gAAAA-c1"},{"type":"context_compaction","encrypted_content":"gAAAA-x1"}],"model":"gpt-5.5","stream":true}`
	left, ok := withoutSeals([]byte(in))
	if !ok || string(left) != want {
		t.Fatalf("got %s", left)
	}

	// reasoning alone is taken out as it was before
	alone := `{"input":[` + codexUser("hi") + `,{"type":"reasoning","id":"rs_1","summary":[],"encrypted_content":"gAAAA-r1"},` +
		`{"type":"function_call","name":"shell","arguments":"{}","call_id":"c1"}],"model":"gpt-5.5"}`
	was, _ := withoutKinds([]byte(alone), "reasoning")
	if got, ok := withoutSeals([]byte(alone)); !ok || string(got) != string(was) {
		t.Fatalf("reasoning alone: %s, was %s", got, was)
	}
	// nothing but a compaction sealed: nothing to take out here
	if got, ok := withoutSeals([]byte(`{"input":[{"type":"compaction","encrypted_content":"gAAAA-c1"},{"type":"message","role":"user","content":"hi"}]}`)); ok {
		t.Fatalf("compaction: %s", got)
	}

	// the next turn, with what the one that refused sealed itself
	refused("thread", "codex@b", []byte(in), left)
	own := `,{"type":"message","role":"assistant","content":[{"type":"output_text","text":"多云"}],"encrypted_content":"gAAAA-b2"}`
	next := strings.Replace(in, `],"model"`, own+`],"model"`, 1)
	if got, ok := withoutRefused("thread", "codex@b", []byte(next)); !ok || string(got) != strings.Replace(want, `],"model"`, own+`],"model"`, 1) {
		t.Fatalf("next turn: %s", got)
	}
	for _, other := range [][2]string{{"thread", "codex@a"}, {"another", "codex@b"}} {
		if got, ok := withoutRefused(other[0], other[1], []byte(next)); ok {
			t.Fatalf("%v: %s", other, got)
		}
	}
}

// Sealed agent_message items carrying Message Type: MESSAGE are replaced with
// a note when another backend can't open them (withoutSeals / withoutRefused),
// while NEW_TASK sealed tasks stay untouched (#7830).
func TestSealsTakenOutHandlesAgentMessages(t *testing.T) {
	fresh(t)
	refusedSeals.Lock()
	refusedSeals.m = map[string]sealsRefused{}
	refusedSeals.Unlock()

	msgA := `{"type":"agent_message","id":"amsg_a","author":"/root/sub","recipient":"/root","content":[{"type":"input_text","text":"Message Type: MESSAGE\nTask name: /root\nSender: /root/sub\nPayload:\n"},{"type":"encrypted_content","encrypted_content":"gAAAAASealedByProviderA=="}]}`
	msgB := `{"type":"agent_message","id":"amsg_b","author":"/root/sub2","recipient":"/root","content":[{"type":"input_text","text":"Message Type: MESSAGE\nTask name: /root\nSender: /root/sub2\nPayload:\n"},{"type":"encrypted_content","encrypted_content":"gAAAAASealedByCodexB=="}]}`
	task := `{"type":"agent_message","id":"amsg_task","author":"/root","recipient":"/root/sub","content":[{"type":"input_text","text":"Message Type: NEW_TASK\nTask name: /root/sub\nPayload:\n"},{"type":"encrypted_content","encrypted_content":"gAAAAASealedTaskA=="}]}`

	// NEW_TASK alone is never stripped by withoutSeals.
	if got, ok := withoutSeals([]byte(`{"input":[` + codexUser("hi") + `,` + task + `]}`)); ok {
		t.Fatalf("NEW_TASK must not be stripped: %s", got)
	}

	// Message Type: MESSAGE is replaced with a note, leaving NEW_TASK intact.
	in := `{"input":[` + codexUser("hi") + `,` + msgA + `,` + task + `],"model":"gpt-5.5"}`
	left, ok := withoutSeals([]byte(in))
	if !ok {
		t.Fatalf("withoutSeals did not strip sealed agent_message MESSAGE")
	}
	if strings.Contains(string(left), "gAAAAASealedByProviderA==") || !strings.Contains(string(left), "left out") {
		t.Fatalf("sealed MESSAGE not replaced with note: %s", left)
	}
	if !strings.Contains(string(left), "gAAAAASealedTaskA==") {
		t.Fatalf("sealed NEW_TASK was stripped: %s", left)
	}
	// the note goes upstream, to OpenAI too on this retry: it names
	// neither magpie nor a vendor
	for _, w := range []string{"magpie", "ChatGPT", "Codex", "OpenAI"} {
		if strings.Contains(strings.ToLower(string(left)), strings.ToLower(w)) {
			t.Fatalf("the note sent upstream names %s: %s", w, left)
		}
	}

	// refused + withoutRefused remembers msgA's seal for codex@b so later turns
	// strip msgA up front while keeping msgB sealed by codex@b itself.
	refused("thread-amsg", "codex@b", []byte(in), left)
	next := `{"input":[` + codexUser("hi") + `,` + msgA + `,` + msgB + `],"model":"gpt-5.5"}`
	got, ok := withoutRefused("thread-amsg", "codex@b", []byte(next))
	if !ok {
		t.Fatalf("withoutRefused did not strip previously refused agent_message seal")
	}
	if strings.Contains(string(got), "gAAAAASealedByProviderA==") || !strings.Contains(string(got), "left out") {
		t.Fatalf("refused msgA was not stripped: %s", got)
	}
	if !strings.Contains(string(got), "gAAAAASealedByCodexB==") {
		t.Fatalf("codex@b's own msgB was wrongly stripped: %s", got)
	}
	if _, ok := withoutRefused("thread-amsg", "provider-a", []byte(next)); ok {
		t.Fatalf("provider-a should still receive its own sealed message")
	}
}
