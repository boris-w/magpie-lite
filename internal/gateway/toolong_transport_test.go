package gateway

import (
	"net"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// overflowTold says an agent's reply tells it the prompt is too long.
func overflowTold(body string) bool {
	return strings.Contains(body, "prompt is too long") || strings.Contains(body, "context_length_exceeded")
}

// A plain 502 from a vendor not seen to say an overflow so is the
// vendor's busy moment, asked again, however long the request: the
// reporter's relay answered "Upstream service temporarily unavailable"
// at 385K, between replies at 454K and 474K (ne9ko9 on Discord).
func TestPlain502IsNotTooLong(t *testing.T) {
	reply := `{"code":"upstream_error","message":"Upstream service temporarily unavailable"}`
	f := &fake{code: 502, ctype: "application/json", reply: reply}
	up := setup(t, provider.Responses, f)
	p := provider.Provider{ID: "fake", Name: "Codex relay", Key: "k", Models: []string{"m1"}, Responses: up.URL + "/v1", Contexts: map[string]int{"m1": 2000}}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	big := strings.Repeat("word ", 2400) // about 3000 tokens as estimated
	code, body := post(t, "/v1/responses", `{"model":"fake/m1","input":"`+big+`"}`)
	if code != 502 || overflowTold(body) || f.calls != 1+lastRetries+replanRounds {
		t.Fatalf("status %d after %d calls (want 502 after %d): %s", code, f.calls, 1+lastRetries+replanRounds, body)
	}
	// a 400 that says it overflowed still says so
	f.code, f.reply, f.calls = 400, `{"error":`+overflowError+`}`, 0
	code, body = post(t, "/v1/responses", `{"model":"fake/m1","input":"`+big+`"}`)
	if code != 400 || !strings.Contains(body, "context_length_exceeded") || f.calls != 1 {
		t.Fatalf("an overflow the vendor said: %d after %d calls: %s", code, f.calls, body)
	}
}

// A provider that can't be reached at all hands the agent the failure to
// connect, not an overflow, whatever the request's size.
func TestUnreachableIsNotTooLong(t *testing.T) {
	setup(t, provider.Responses, &fake{})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close() // nothing listens there now
	p := provider.Provider{ID: "fake", Name: "Codex relay", Key: "k", Models: []string{"m1"}, Responses: "http://" + addr + "/v1", Contexts: map[string]int{"m1": 2000}}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	big := strings.Repeat("word ", 2400)
	code, body := post(t, "/v1/responses", `{"model":"fake/m1","input":"`+big+`"}`)
	if code < 500 || overflowTold(body) {
		t.Fatalf("unreachable: %d %s", code, body)
	}
}

// A model that has answered a prompt holds one of that size, whatever its
// window is said to be: gpt-6-astra, said at 272K, answered 454K and 474K
// in the reporter's session. A refusal that says the request is too long
// (saysLength, the one any vendor's is read by), of a request no larger,
// is the vendor's error, not an overflow; one well past what was answered
// still is.
func TestWindowNotBelowWhatWasAnswered(t *testing.T) {
	fresh(t)
	long := `{"error":{"message":"Request too large. Please shorten it and try again."}}`
	answered := `{"id":"ok","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5000,"completion_tokens":1,"total_tokens":5001}}`
	s := &scripted{replies: []reply{{400, "", long}, {200, "", answered}, {400, "", long}, {400, "", long}}}
	roomyMember(t, "relay", 2000, s)
	srv := New()
	ask := func(words int) (int, string) {
		return postAs(t, srv, "", `{"model":"relay/m","messages":[{"role":"user","content":"`+strings.Repeat("word ", words)+`"}]}`)
	}
	// nothing answered yet: about 2000, past half the window of 2000
	if code, body := ask(1600); code != 400 || !overflowTold(body) {
		t.Fatalf("before an answer: %d %s", code, body)
	}
	if code, body := ask(10); code != 200 {
		t.Fatalf("the answer of 5000: %d %s", code, body)
	}
	if code, body := ask(1600); code != 400 || overflowTold(body) || !strings.Contains(body, "Request too large") {
		t.Fatalf("after an answer of 5000, at about 2000: %d %s", code, body)
	}
	// about 7500, past half of 5000
	if code, body := ask(6000); code != 400 || !overflowTold(body) {
		t.Fatalf("well past what was answered: %d %s", code, body)
	}
}

// The window an overflow is inferred against is no less than the most the
// provider's list says the model may be asked for: a Codex entry's
// max_context_window of 872K above its 272K context_window, which Codex
// is handed and works to (ne9ko9 on Discord: Codex's window 828,400).
func TestWindowNotBelowListedMax(t *testing.T) {
	long := `{"error":{"message":"Request too large. Please shorten it and try again."}}`
	f := &fake{code: 400, ctype: "application/json", reply: long}
	up := setup(t, provider.Chat, f)
	if err := catalog.SaveLive("fake", up.URL+"/v1", []catalog.Model{{ID: "m1", Context: 2000, MaxContext: 8000}}); err != nil {
		t.Fatal(err)
	}
	p, err := provider.Find("fake")
	if err != nil {
		t.Fatal(err)
	}
	// its working window, as the reporter's 272K
	p.Contexts = map[string]int{"m1": 2000}
	if err := provider.Save(*p); err != nil {
		t.Fatal(err)
	}
	if w := windowOf(*p, "m1"); w != 2000 {
		t.Fatalf("the window is %d, want 2000", w)
	}
	ask := func(words int) (int, string) {
		return post(t, "/v1/chat/completions", `{"model":"fake/m1","messages":[{"role":"user","content":"`+strings.Repeat("word ", words)+`"}]}`)
	}
	// about 3000: past half of 2000, under half of 8000
	if code, body := ask(2400); code != 400 || overflowTold(body) {
		t.Fatalf("about 3000, within the max: %d %s", code, body)
	}
	// about 10000, past half the max
	if code, body := ask(8000); code != 400 || !overflowTold(body) || !strings.Contains(body, "8000") {
		t.Fatalf("past the max: %d %s", code, body)
	}
}
