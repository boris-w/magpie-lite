package netproxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

func TestParseScutil(t *testing.T) {
	out := `<dictionary> {
  ExceptionsList : <array> {
    0 : 127.0.0.1
    1 : *.local
  }
  HTTPEnable : 1
  HTTPPort : 7890
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 1
  HTTPSPort : 7891
  HTTPSProxy : 127.0.0.1
  SOCKSEnable : 1
  SOCKSPort : 7892
  SOCKSProxy : 127.0.0.1
}`
	p := parseScutil(out)
	if p.URL != "http://127.0.0.1:7891" || len(p.Bypass) != 2 || p.Bypass[1] != "*.local" {
		t.Fatalf("%+v", p)
	}
	// each entry alone, for Codex's reqwest, which takes the HTTP one for
	// an http:// URL and never the HTTPS or SOCKS one
	if p.HTTP != "http://127.0.0.1:7890" || p.SOCKS != "socks5://127.0.0.1:7892" {
		t.Fatalf("entries: %+v", p)
	}
	if p := parseScutil("<dictionary> {\n  SOCKSEnable : 1\n  SOCKSPort : 1080\n  SOCKSProxy : 10.0.0.2\n}"); p.URL != "socks5://10.0.0.2:1080" || p.HTTP != "" || p.SOCKS != p.URL {
		t.Fatalf("socks: %+v", p)
	}
	if p := parseScutil("<dictionary> {\n  HTTPSEnable : 1\n  HTTPSPort : 7890\n  HTTPSProxy : 127.0.0.1\n}"); p.URL != "http://127.0.0.1:7890" || p.HTTP != "" {
		t.Fatalf("https only: %+v", p)
	}
	if p := parseScutil("<dictionary> {\n  HTTPEnable : 0\n  HTTPProxy : x\n}"); p.URL != "" {
		t.Fatalf("off: %+v", p)
	}
}

func TestParseWindows(t *testing.T) {
	for server, want := range map[string]string{
		"127.0.0.1:7890":                     "http://127.0.0.1:7890",
		"http=127.0.0.1:1;https=127.0.0.1:2": "http://127.0.0.1:2",
		"socks=127.0.0.1:1080":               "socks5://127.0.0.1:1080",
		"":                                   "",
	} {
		if got := parseWindows(server, "").URL; got != want {
			t.Errorf("%q: %q, want %q", server, got, want)
		}
	}
	// reqwest reads ProxyServer as one address: a list per protocol isn't one
	if p := parseWindows("127.0.0.1:7890", ""); p.HTTP != "http://127.0.0.1:7890" {
		t.Fatalf("one for all: %+v", p)
	}
	if p := parseWindows("http=127.0.0.1:1;https=127.0.0.1:2;socks=127.0.0.1:3", ""); p.HTTP != "" || p.SOCKS != "socks5://127.0.0.1:3" {
		t.Fatalf("per protocol: %+v", p)
	}
	p := parseWindows("127.0.0.1:7890", "*.corp;<local>")
	if !bypassed("git.corp", p.Bypass) || !bypassed("intranet", p.Bypass) || bypassed("chatgpt.com", p.Bypass) {
		t.Fatalf("bypass: %+v", p.Bypass)
	}
}

var farFuture = time.Now().Add(time.Hour)
var zero time.Time

// A request HTTP1 names goes over HTTP/1.1, its TLS hello offering no h2,
// though its transport has already spoken HTTP/2 to that server (which
// leaves h2 in the TLS config a clone copies: a server that took it would
// be sent HTTP/1.1 on an HTTP/2 connection), and with a provider's own
// proxy too. Every other request still gets HTTP/2.
func TestDispatchHTTP1(t *testing.T) {
	var mu sync.Mutex
	offered := map[string]bool{} // the client's address → its hello offered h2
	var got []string
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, r.URL.Path+" "+r.Proto+map[bool]string{true: " (h2 offered)"}[offered[r.RemoteAddr]])
	}))
	srv.EnableHTTP2 = true
	srv.TLS = &tls.Config{GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		mu.Lock()
		defer mu.Unlock()
		offered[h.Conn.RemoteAddr().String()] = slices.Contains(h.SupportedProtos, "h2")
		return nil, nil
	}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	d := Dispatch(&http.Transport{Proxy: Func, ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{RootCAs: pool}}).(*dispatch)
	t.Cleanup(d.CloseIdleConnections)
	was := HTTP1
	HTTP1 = func(u *url.URL) bool { return strings.HasPrefix(u.Path, "/h1") }
	t.Cleanup(func() { HTTP1 = was })
	for _, c := range []struct {
		path   string
		choice string
	}{{"/h2", ""}, {"/h1", ""}, {"/h1/own", "direct"}, {"/h2/own", "direct"}} {
		req, _ := http.NewRequestWithContext(With(context.Background(), c.choice), http.MethodGet, srv.URL+c.path, nil)
		res, err := d.RoundTrip(req)
		if err != nil {
			t.Fatalf("%s: %v", c.path, err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
	}
	want := []string{"/h2 HTTP/2.0 (h2 offered)", "/h1 HTTP/1.1", "/h1/own HTTP/1.1", "/h2/own HTTP/2.0 (h2 offered)"}
	if !slices.Equal(got, want) {
		t.Fatalf("asked\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Each check Watch hands out keeps its own last value: a move is seen,
// once, by every check, on the first call it makes after it (#4824).
func TestWatchSeesTheGlobalProxyMove(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w := Watch()
	settings.Save(settings.Settings{Proxy: "socks5://127.0.0.1:1080"})
	if w() {
		t.Fatal("the first call sees a move")
	}
	settings.Save(settings.Settings{Proxy: "direct"})
	if !w() {
		t.Fatal("the move went unseen")
	}
	if w() {
		t.Fatal("the setting standing is a move the second time")
	}
	v := Watch()
	if v() {
		t.Fatal("a check of its own starts in the middle")
	}
}
