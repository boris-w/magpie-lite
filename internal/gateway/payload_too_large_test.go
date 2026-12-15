package gateway

import (
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

func TestPayloadTooLargeSkipsSameMemberAccounts(t *testing.T) {
	fresh(t)
	a := &scripted{replies: []reply{{413, "", "Request Entity Too Large"}}}
	b := &scripted{replies: []reply{{200, "", chatOK}}}
	up := httptest.NewServer(a)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "a", Name: "A", Key: "first", Keys: []provider.KeyAccount{{Key: "second"}}, Chat: up.URL + "/v1", Models: []string{"m"}}); err != nil {
		t.Fatal(err)
	}
	scriptedOn(t, "b", provider.Chat, b)
	if err := provider.SaveGroup(provider.Group{Name: "G", Members: []string{"a/m", "b/m"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	s := New()
	code, body := postAs(t, s, "", `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 || !strings.Contains(body, "hello") || a.n != 1 || b.n != 1 {
		t.Fatalf("byte cap accounts: %d %s (a %d, b %d)", code, body, a.n, b.n)
	}
}

func TestPayloadTooLargeOverWindowTriesMemberWithRoom(t *testing.T) {
	fresh(t)
	a := &scripted{replies: []reply{{413, "", `{"error":{"type":"request_too_large","message":"Request exceeds the maximum size"}}`}}}
	b := &scripted{replies: []reply{{200, "", chatOK}}}
	c := &scripted{replies: []reply{{200, "", chatOK}}}
	for _, member := range []struct {
		id     string
		reply  *scripted
		window int
	}{{"a", a, 2000}, {"b", b, 2000}, {"c", c, 10000}} {
		up := httptest.NewServer(member.reply)
		t.Cleanup(up.Close)
		if err := provider.Save(provider.Provider{ID: member.id, Name: member.id, Key: "synthetic", Chat: up.URL + "/v1", Models: []string{"m"}, Contexts: map[string]int{"m": member.window}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := provider.SaveGroup(provider.Group{Name: "G", Members: []string{"a/m", "b/m", "c/m"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	s := New()
	code, body := postAs(t, s, "", `{"model":"group/g","messages":[{"role":"user","content":"`+strings.Repeat("word ", 2400)+`"}]}`)
	route := lastRoute(s)
	// text past a's and b's windows isn't sent them at all (roomy): only
	// c, which holds it, is asked
	if code != 200 || !strings.Contains(body, "hello") || a.n != 0 || b.n != 0 || c.n != 1 || len(route.Tries) != 1 || route.Tries[0].ID != "c" {
		t.Fatalf("text overflow: %d %s (a %d, b %d, c %d), tries %+v", code, body, a.n, b.n, c.n, route.Tries)
	}
}

func TestPayloadTooLargeErrorShapes(t *testing.T) {
	for _, proto := range []provider.Protocol{provider.Responses, provider.Chat, provider.Anthropic, provider.Gemini} {
		t.Run(string(proto), func(t *testing.T) {
			msg := "Factory: request_too_large: Request exceeds the maximum size"
			held := newHoldWriter(httptest.NewRecorder(), true)
			writeError(held, proto, 413, msg)
			if strings.Contains(string(held.errBody()), "byte limit") {
				t.Fatal("byte hint added before other members were tried")
			}
			immediate := httptest.NewRecorder()
			writeError(newHoldWriter(immediate, false), proto, 413, msg)
			if strings.Count(immediate.Body.String(), "byte limit") != 1 {
				t.Fatal("final unheld byte refusal lost its hint")
			}
			for range 2 { // another Magpie can relay a message already carrying the hint
				w := httptest.NewRecorder()
				status := writeError(w, proto, 413, msg)
				var body struct {
					Error struct {
						Type    string `json:"type"`
						Message string `json:"message"`
						Code    any    `json:"code"`
					} `json:"error"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if status != 413 || w.Code != 413 || body.Error.Code == "context_length_exceeded" || strings.Count(body.Error.Message, "byte limit") != 1 {
					t.Fatalf("byte refusal mapped to context overflow: %d %s", status, w.Body.String())
				}
				if proto == provider.Anthropic && body.Error.Type != "request_too_large" {
					t.Fatalf("wrong Anthropic error type: %s", w.Body.String())
				}
				msg = body.Error.Message
			}
		})
	}
}

// A vendor's byte cap reaches an agent on the OpenAI routes in words pi
// knows (its overflow.ts matches request_too_large), so pi compacts and
// tries once more instead of stopping — @wilsonxuuuu on X, whose pi got
// an api_error 413 and never compacted.
func TestPayloadTooLargeSaysRequestTooLargeToPi(t *testing.T) {
	const nginx = "<html>\r\n<head><title>413 Request Entity Too Large</title></head>\r\n<body>\r\n<center><h1>413 Request Entity Too Large</h1></center>\r\n<hr><center>nginx</center>\r\n</body>\r\n</html>\r\n"
	piOverflow := regexp.MustCompile(`(?i)request_too_large`)
	fresh(t)
	scriptedOn(t, "a", provider.Chat, &scripted{replies: []reply{{413, "text/html", nginx}}})
	code, body := postAs(t, New(), "", `{"model":"a/m","messages":[{"role":"user","content":"hi"}]}`)
	if code != 413 || !piOverflow.MatchString(body) || !strings.Contains(body, "byte limit") || strings.Contains(body, "context_length_exceeded") {
		t.Fatalf("byte cap on the chat route: %d %s", code, body)
	}
}
