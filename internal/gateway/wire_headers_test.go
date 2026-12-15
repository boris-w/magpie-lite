package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// A recent call keeps its HTTP headers both ways (usrname1833 on Discord:
// 查看原始请求和原始响应的http头): the client's, what magpie sent upstream,
// and the head of what came back, every secret taken out by what the
// header is, the rest as it went.
func TestRecentCallHeadersBothWays(t *testing.T) {
	fresh(t)
	const upKey = "sk-upstream-0123456789abcdefghij"
	vendor := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		w.Header().Set("Anthropic-Ratelimit-Tokens-Remaining", "9000")
		w.Header().Set("X-Request-Id", "req-vendor-77")
		archiveVendor{}.ServeHTTP(w, r) // and its Set-Cookie
	})
	serveOn(t, "fake", upKey, []string{"m1"}, vendor)
	s := New()
	archivePost(t, s)
	c := s.Recent()[0]
	h := c.Headers()
	if h == nil {
		t.Fatal("no headers kept")
	}
	data, _ := json.Marshal(h)
	for _, secret := range []string{upKey, "magpie-gateway-key", "another-secret", "cookie-secret", "abc123"} {
		if strings.Contains(string(data), secret) {
			t.Errorf("%s shown:\n%s", secret, data)
		}
	}
	// the client's, as it reached magpie
	if got := h.Request["User-Agent"]; len(got) != 1 || got[0] != "claude-cli/2.1.0" {
		t.Errorf("client's User-Agent %v", got)
	}
	if got := h.Request["Authorization"]; len(got) != 1 || got[0] == "" {
		t.Errorf("client's Authorization %v: masked, not gone", got)
	}
	if len(h.Upstream) != 1 {
		t.Fatalf("upstream %+v", h.Upstream)
	}
	u := h.Upstream[0]
	if u.Method != "POST" || !strings.HasSuffix(u.URL, "/v1/chat/completions") || u.Plugin != "" {
		t.Errorf("sent %s %s (plugin %q)", u.Method, u.URL, u.Plugin)
	}
	if got := u.Request["Authorization"]; len(got) != 1 || strings.Contains(got[0], upKey) {
		t.Errorf("upstream Authorization %v", got)
	}
	if http.Header(u.Request).Get("Content-Type") == "" {
		t.Errorf("upstream headers %v", u.Request)
	}
	if u.Status != 200 || u.Proto != "HTTP/1.1" || u.Error != "" {
		t.Errorf("answered %d %s %q", u.Status, u.Proto, u.Error)
	}
	resp := http.Header(u.Response)
	if resp.Get("X-Request-Id") != "req-vendor-77" || resp.Get("Anthropic-Ratelimit-Tokens-Remaining") != "9000" ||
		resp.Get("Content-Type") != "application/json" || resp.Get("Set-Cookie") == "" {
		t.Errorf("upstream response headers %v", resp)
	}
}

// Each upstream try is kept in the order it went, a retry on the next key
// too.
func TestRecentCallHeadersEachTry(t *testing.T) {
	fresh(t)
	k := &keyed{fail: map[string]int{"ka-first-secret": 429}}
	serveOn(t, "fake", "ka-first-secret", []string{"m1"}, k, "kb-second-secret")
	s := New()
	if code, body := postAs(t, s, "", `{"model":"fake/m1","messages":[{"role":"user","content":"hi"}]}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	h := s.Recent()[0].Headers()
	if h == nil || len(h.Upstream) != 2 || h.Upstream[0].Status != 429 || h.Upstream[1].Status != 200 {
		t.Fatalf("tries %+v (vendor saw %v)", h, k.tried)
	}
	data, _ := json.Marshal(h)
	if strings.Contains(string(data), "first-secret") || strings.Contains(string(data), "second-secret") {
		t.Errorf("a key shown:\n%s", data)
	}
}

// An address keeps no secret: a password, a key in its query or path.
func TestScrubURL(t *testing.T) {
	u, _ := url.Parse("https://user:pass-secret@generativelanguage.googleapis.com/v1beta/models/g:streamGenerateContent?alt=sse&key=AIzaSyA-0123456789abcdefghijklmnopqrstu#frag")
	got := scrubURL(u)
	for _, secret := range []string{"pass-secret", "user:", "AIzaSyA-0123456789abcdefghijklmnopqrstu", "frag"} {
		if strings.Contains(got, secret) {
			t.Errorf("%s in %s", secret, got)
		}
	}
	if !strings.Contains(got, "generativelanguage.googleapis.com/v1beta/models/g:streamGenerateContent") || !strings.Contains(got, "alt=sse") {
		t.Errorf("address lost: %s", got)
	}
}
