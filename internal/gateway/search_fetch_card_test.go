package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// fetchCardHistory is a Claude Code turn after one the card was shown in,
// with a web_fetch Anthropic's own server ran beside it.
const fetchCardHistory = `{"model":"%MODEL%","max_tokens":100,"stream":false,"tools":[{"type":"web_fetch_20250910","name":"web_fetch"}],"messages":[
	{"role":"user","content":"read go.dev"},
	{"role":"assistant","content":[
		{"type":"server_tool_use","id":"srvtoolu_magpiefetch_18a0b1c2d3e4f5a600000001","name":"web_fetch","input":{"url":"https://go.dev/doc/go1.24"}},
		{"type":"web_fetch_tool_result","tool_use_id":"srvtoolu_magpiefetch_18a0b1c2d3e4f5a600000001","content":{"type":"web_fetch_result","url":"https://go.dev/doc/go1.24","content":{"type":"document","source":{"type":"text","media_type":"text/plain","data":"MAGPIE_CARD_TEXT"},"title":"Go 1.24"},"retrieved_at":"2026-12-09T00:00:00Z"}},
		{"type":"server_tool_use","id":"srvtoolu_01ANTHROPICOWN","name":"web_fetch","input":{"url":"https://go.dev/dl/"}},
		{"type":"web_fetch_tool_result","tool_use_id":"srvtoolu_01ANTHROPICOWN","content":{"type":"web_fetch_result","url":"https://go.dev/dl/","content":{"type":"document","source":{"type":"text","media_type":"text/plain","data":"ANTHROPIC_FETCHED"}},"retrieved_at":"2026-12-09T00:00:00Z"}},
		{"type":"text","text":"Go 1.24 came out in February."}]},
	{"role":"assistant","content":[
		{"type":"server_tool_use","id":"srvtoolu_magpiefetch_18a0b1c2d3e4f5a600000002","name":"web_fetch","input":{"url":"ftp://x"}},
		{"type":"web_fetch_tool_result","tool_use_id":"srvtoolu_magpiefetch_18a0b1c2d3e4f5a600000002","content":{"type":"web_fetch_tool_result_error","error_code":"invalid_tool_input"}}]},
	{"role":"user","content":"and Go 1.25?"}]}`

// The cards come out of a Messages request relayed as the client wrote it,
// and nothing else does: Anthropic's own web_fetch, the text, the other
// messages. A request with none comes back byte for byte.
func TestOwnCardsOut(t *testing.T) {
	got := ownCardsOut([]byte(fetchCardHistory))
	if !json.Valid(got) {
		t.Fatalf("not JSON: %s", got)
	}
	if bytes.Contains(got, []byte(fetchCardMark)) || bytes.Contains(got, []byte("MAGPIE_CARD_TEXT")) {
		t.Errorf("a card is still in the request: %s", got)
	}
	for _, kept := range []string{"srvtoolu_01ANTHROPICOWN", "ANTHROPIC_FETCHED", "Go 1.24 came out in February.", "read go.dev", "and Go 1.25?", "web_fetch_20250910"} {
		if !bytes.Contains(got, []byte(kept)) {
			t.Errorf("%q was lost: %s", kept, got)
		}
	}
	var msgs struct{ Messages []json.RawMessage }
	_ = json.Unmarshal(got, &msgs)
	if len(msgs.Messages) != 3 {
		t.Errorf("an assistant message of cards alone should go, leaving 3: %s", got)
	}
	none := []byte(strings.ReplaceAll(fetchCardHistory, fetchCardMark, "srvtoolu_01OTHER_"))
	if again := ownCardsOut(none); !bytes.Equal(again, none) {
		t.Errorf("a request with no card changed: %s", again)
	}
}

// fetchCardVendor answers every API with a word of text, keeping each
// request it was sent.
type fetchCardVendor struct {
	proto provider.Protocol
	mu    sync.Mutex
	got   []byte
}

func (v *fetchCardVendor) last() []byte {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.got
}

func (v *fetchCardVendor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	v.mu.Lock()
	v.got = b
	v.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch v.proto {
	case provider.Responses:
		io.WriteString(w, `{"id":"r1","object":"response","status":"completed","model":"m","output":[{"type":"message","id":"msg1","role":"assistant","content":[{"type":"output_text","text":"vendor-ok"}]}],"usage":{"input_tokens":5,"output_tokens":5}}`)
	case provider.Chat:
		io.WriteString(w, `{"id":"c1","object":"chat.completion","model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"vendor-ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":5}}`)
	default:
		io.WriteString(w, `{"id":"m1","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"vendor-ok"}],"stop_reason":"end_turn","usage":{"input_tokens":5,"output_tokens":5}}`)
	}
}

// The history that carries the cards back reaches every upstream without
// them: a Messages one given the client's body as it came (an Anthropic API
// key, a relay) keeps Anthropic's own web_fetch and loses only magpie's;
// a translated one is given neither, as magpie's web_search card isn't.
// So with the cards Kelivo sends back as its own calls (kelivoCardHistory):
// every upstream loses them and keeps the rest.
func TestFetchCardsNeverReachAnUpstream(t *testing.T) {
	cases := []struct {
		name, history           string
		gone, kept, keptByAsked []string
	}{
		{"cards", fetchCardHistory, []string{fetchCardMark, "MAGPIE_CARD_TEXT"},
			[]string{"Go 1.24 came out in February.", "and Go 1.25?", "read go.dev"}, []string{"srvtoolu_01ANTHROPICOWN"}},
		{"kelivo", kelivoCardHistory, kelivoGone, kelivoKept, nil},
	}
	for _, upAPI := range []provider.Protocol{provider.Anthropic, provider.Chat, provider.Responses} {
		for _, c := range cases {
			t.Run(string(upAPI)+"/"+c.name, func(t *testing.T) {
				fresh(t)
				up := &fetchCardVendor{proto: upAPI}
				vendor := httptest.NewServer(up)
				t.Cleanup(vendor.Close)
				p := provider.Provider{ID: "fc", Name: "FC", Key: "k", Models: []string{"m"}}
				switch upAPI {
				case provider.Responses:
					p.Responses = vendor.URL + "/v1"
				case provider.Chat:
					p.Chat = vendor.URL + "/v1"
				default:
					p.Anthropic = vendor.URL
				}
				if err := provider.Save(p); err != nil {
					t.Fatal(err)
				}
				srv := httptest.NewServer(New().Handler())
				t.Cleanup(srv.Close)
				ask := strings.Replace(c.history, "%MODEL%", "fc/m", 1)
				for _, path := range []string{"/v1/messages", "/v1/messages/count_tokens"} {
					if upAPI != provider.Anthropic && path != "/v1/messages" {
						continue
					}
					res, err := http.Post(srv.URL+path, "application/json", strings.NewReader(ask))
					if err != nil {
						t.Fatal(err)
					}
					reply, _ := io.ReadAll(res.Body)
					res.Body.Close()
					if res.StatusCode != 200 {
						t.Fatalf("%s: %d %s", path, res.StatusCode, reply)
					}
					sent := up.last()
					if len(sent) == 0 {
						t.Fatalf("%s: nothing reached the upstream", path)
					}
					for _, gone := range c.gone {
						if bytes.Contains(sent, []byte(gone)) {
							t.Errorf("%s: magpie's card (%q) reached the upstream: %s", path, gone, sent)
						}
					}
					for _, kept := range c.kept {
						if !bytes.Contains(sent, []byte(kept)) {
							t.Errorf("%s: %q was lost: %s", path, kept, sent)
						}
					}
					for _, kept := range c.keptByAsked {
						if upAPI == provider.Anthropic && !bytes.Contains(sent, []byte(kept)) {
							t.Errorf("%s: Anthropic's own %q was taken out: %s", path, kept, sent)
						}
					}
					if path == "/v1/messages" && !bytes.Contains(reply, []byte("vendor-ok")) {
						t.Errorf("%s: %s", path, reply)
					}
				}
			})
		}
	}
}
