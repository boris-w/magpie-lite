package gui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/settings"
)

// onePortHome is a fresh magpie home for one test: settings and keys of
// its own.
func onePortHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("MAGPIE_ADDR", "")
	t.Setenv("MAGPIE_PUBLIC_URL", "")
	t.Setenv("MAGPIE_TRUST_PROXY", "")
}

// onePortKey shares magpie and makes an enabled gateway key.
func onePortKey(t *testing.T) string {
	t.Helper()
	s := settings.Load()
	s.LAN = true
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	k, err := access.Update("add-key", access.Change{Name: "nginx"})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// onePortCall is a request to h from peer, with hdr's pairs, the page's
// cookie added when cookie isn't "".
func onePortCall(t *testing.T, h http.Handler, method, target, peer, host, cookie string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	var body *strings.Reader
	if method == "POST" {
		body = strings.NewReader(`{"model":"none/none","messages":[{"role":"user","content":"hi"}]}`)
	} else {
		body = strings.NewReader("")
	}
	r := httptest.NewRequest(method, target, body)
	r.RemoteAddr = peer
	r.Host = host
	r.Header.Set("Content-Type", "text/plain") // a page's "simple" POST
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: "magpie_web_3430", Value: cookie})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const onePortWebKey = "0123456789abcdef0123456789abcdef"

func onePortPage(reached *bool) http.Handler {
	return webServed("3430", onePortWebKey, "", nil, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		*reached = true
		rw.WriteHeader(http.StatusTeapot)
	}))
}

// No file of the page is at a client route, where the gateway would
// answer in its place.
func TestWebAssetsAreNoClientPath(t *testing.T) {
	fs.WalkDir(staticFS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && gateway.ClientPath("/"+p) {
			t.Errorf("the page's /%s is a gateway client route", p)
		}
		return nil
	})
}

// An agent here keeps the gateway's own port, key-free from loopback as
// before; only the page's port judges every client route as from another
// machine, and MAGPIE_TRUST_PROXY (a proxy that signs its clients in)
// doesn't make the page's port local again.
func TestWebOnePortAgentsHereUseTheGatewayPort(t *testing.T) {
	onePortHome(t)
	g := gateway.New()
	prev := served.Swap(g)
	t.Cleanup(func() { served.Store(prev) })
	var reached bool
	page := onePortPage(&reached)
	if w := onePortCall(t, g.Front(), "GET", "/v1/models", "127.0.0.1:50001", "127.0.0.1:3425", ""); w.Code != 200 {
		t.Fatalf("an agent here on the gateway's port: %d: %s", w.Code, w.Body.String())
	}
	w := onePortCall(t, page, "GET", "/v1/models", "127.0.0.1:50001", "127.0.0.1:3430", "")
	if w.Code != 403 || !strings.Contains(w.Body.String(), "page port") || !strings.Contains(w.Body.String(), gateway.URL()) {
		t.Fatalf("an agent here on the page's port, not shared: %d: %s", w.Code, w.Body.String())
	}
	t.Setenv("MAGPIE_TRUST_PROXY", "1")
	if w := onePortCall(t, page, "POST", "/v1/chat/completions", "127.0.0.1:50001", "127.0.0.1:3430", ""); w.Code != 403 {
		t.Fatalf("with MAGPIE_TRUST_PROXY, the page's port: %d: %s", w.Code, w.Body.String())
	}
	key := onePortKey(t)
	if w := onePortCall(t, page, "POST", "/mcp/magpie/web-search", "127.0.0.1:50001", "127.0.0.1", ""); w.Code != 401 && w.Code != 429 {
		t.Fatalf("with MAGPIE_TRUST_PROXY, shared, the page's port's MCP without a key: %d: %s", w.Code, w.Body.String())
	}
	if w := onePortCall(t, page, "GET", "/v1/models", "127.0.0.1:50001", "127.0.0.1", "", "Authorization", "Bearer "+key); w.Code != 200 {
		t.Fatalf("the page's port with a gateway key: %d: %s", w.Code, w.Body.String())
	}
}
