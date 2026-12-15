package gateway

import (
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/yetone/magpie/internal/provider"
)

const ownPrompt = "Answer in Chinese."

// liucl on X: the text the user gave a model goes after the agent's own
// system prompt, in each API's own place for it, the agent's prompt and
// the rest of the body as the agent wrote them.
func TestModelSystemAfterTheAgentsPrompt(t *testing.T) {
	for _, c := range []struct {
		name string
		from provider.Protocol
		in   string
		want string
	}{
		{"anthropic none", provider.Anthropic,
			`{"model":"m","messages":[{"role":"user","content":"hi"}]}`,
			`{"system":"Answer in Chinese.","model":"m","messages":[{"role":"user","content":"hi"}]}`},
		{"anthropic null", provider.Anthropic,
			`{"model":"m","system":null,"messages":[]}`,
			`{"model":"m","system":"Answer in Chinese.","messages":[]}`},
		{"anthropic string", provider.Anthropic,
			`{"model":"m","system":"You are Claude Code.","messages":[]}`,
			`{"model":"m","system":"You are Claude Code.\n\nAnswer in Chinese.","messages":[]}`},
		{"anthropic blocks", provider.Anthropic,
			`{"model":"m","system":[{"type":"text","text":"You are Claude Code."},{"type":"text","text":"Rules.","cache_control":{"type":"ephemeral"}}],"messages":[]}`,
			`{"model":"m","system":[{"type":"text","text":"You are Claude Code."},{"type":"text","text":"Rules.","cache_control":{"type":"ephemeral"}},{"text":"\n\nAnswer in Chinese.","type":"text"}],"messages":[]}`},
		{"chat none", provider.Chat,
			`{"model":"m","messages":[{"role":"user","content":"hi"}]}`,
			`{"model":"m","messages":[{"content":"Answer in Chinese.","role":"system"},{"role":"user","content":"hi"}]}`},
		{"chat run of system and developer", provider.Chat,
			`{"model":"m","messages":[{"role":"system","content":"A"},{"role":"developer","content":"B"},{"role":"user","content":"hi"},{"role":"system","content":"late"}]}`,
			`{"model":"m","messages":[{"role":"system","content":"A"},{"role":"developer","content":"B\n\nAnswer in Chinese."},{"role":"user","content":"hi"},{"role":"system","content":"late"}]}`},
		{"chat parts", provider.Chat,
			`{"model":"m","messages":[{"role":"system","content":[{"type":"text","text":"A"}]},{"role":"user","content":"hi"}]}`,
			`{"model":"m","messages":[{"role":"system","content":[{"type":"text","text":"A"},{"text":"\n\nAnswer in Chinese.","type":"text"}]},{"role":"user","content":"hi"}]}`},
		{"responses string input", provider.Responses,
			`{"model":"m","instructions":"base","input":"hi"}`,
			`{"model":"m","instructions":"base","input":[{"content":[{"text":"Answer in Chinese.","type":"input_text"}],"role":"developer","type":"message"},{"content":"hi","role":"user"}]}`},
		{"responses after the leading developer items", provider.Responses,
			`{"model":"m","instructions":"base","input":[{"type":"message","role":"developer","content":[{"type":"input_text","text":"perms"}]},{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`,
			`{"model":"m","instructions":"base","input":[{"type":"message","role":"developer","content":[{"type":"input_text","text":"perms"}]},{"content":[{"text":"Answer in Chinese.","type":"input_text"}],"role":"developer","type":"message"},{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`},
		{"responses with none first", provider.Responses,
			`{"model":"m","input":[{"role":"user","content":"hi"}]}`,
			`{"model":"m","input":[{"content":[{"text":"Answer in Chinese.","type":"input_text"}],"role":"developer","type":"message"},{"role":"user","content":"hi"}]}`},
		{"responses on from a stored response", provider.Responses,
			`{"model":"m","previous_response_id":"resp_1","input":[{"role":"user","content":"hi"}]}`,
			`{"model":"m","previous_response_id":"resp_1","input":[{"role":"user","content":"hi"}]}`},
		{"gemini none", provider.Gemini,
			`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`,
			`{"systemInstruction":{"parts":[{"text":"Answer in Chinese."}]},"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`},
		{"gemini parts", provider.Gemini,
			`{"systemInstruction":{"parts":[{"text":"A"}]},"contents":[]}`,
			`{"systemInstruction":{"parts":[{"text":"A"},{"text":"\n\nAnswer in Chinese."}]},"contents":[]}`},
		{"gemini snake case", provider.Gemini,
			`{"system_instruction":{"parts":[{"text":"A"}]},"contents":[]}`,
			`{"system_instruction":{"parts":[{"text":"A"},{"text":"\n\nAnswer in Chinese."}]},"contents":[]}`},
		{"gemini null", provider.Gemini,
			`{"systemInstruction":null,"contents":[]}`,
			`{"systemInstruction":{"parts":[{"text":"Answer in Chinese."}]},"contents":[]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := string(addSystem(c.from, []byte(c.in), ownPrompt))
			if got != c.want {
				t.Errorf("got\n%s\nwant\n%s", got, c.want)
			}
			if !gjson.Valid(got) {
				t.Errorf("not JSON: %s", got)
			}
		})
	}
}

// No text, or a body that isn't a JSON object, is sent byte for byte.
func TestModelSystemNoneLeavesTheBody(t *testing.T) {
	for _, from := range []provider.Protocol{provider.Anthropic, provider.Chat, provider.Responses, provider.Gemini} {
		for _, in := range []string{
			`{ "model" : "m", "system":"S", "messages":[ {"role":"system","content":"S"} ], "input":"hi" }`,
			`not json`, `[1]`,
		} {
			text := ownPrompt
			if strings.HasPrefix(in, "{") {
				text = ""
			}
			if got := string(addSystem(from, []byte(in), text)); got != in {
				t.Errorf("%s %q: changed to %q", from, in, got)
			}
		}
	}
}

// bodies is a vendor that keeps every body it is sent and answers in
// its API.
type bodies struct {
	mu   sync.Mutex
	seen []string
}

func (b *bodies) last() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.seen) == 0 {
		return ""
	}
	return b.seen[len(b.seen)-1]
}

func (b *bodies) vendor(api provider.Protocol) http.HandlerFunc {
	reply := vendorReply(api, 200, "x")
	return func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		b.mu.Lock()
		b.seen = append(b.seen, string(raw))
		b.mu.Unlock()
		switch {
		case api == provider.Responses:
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"id":"resp_1","object":"response","status":"completed","model":"sol","output":[{"type":"message","id":"m1","role":"assistant","status":"completed","content":[{"type":"output_text","text":"hello","annotations":[]}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`)
		case strings.HasSuffix(r.URL.Path, "/count_tokens"):
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"input_tokens":7}`)
		default:
			r.Body = io.NopCloser(strings.NewReader(string(raw)))
			reply(w, r)
		}
	}
}

// chatSystem is the text of a Chat request's system and developer
// messages, in order.
func chatSystem(b string) string {
	var out []string
	for _, m := range gjson.Get(b, "messages").Array() {
		if isSystemRole(m) {
			out = append(out, m.Get("content").String())
		}
	}
	return strings.Join(out, "|")
}
