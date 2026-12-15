package netproxy

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The login Settings › Proxy saves (微雨南山 on Discord): a username and
// a password typed in fields of their own, each percent-encoded into the
// address's userinfo as the page's proxyAddress does
// (encodeURIComponent). These are the page's own bytes for them.
const (
	loginUser    = "me@corp:x"
	loginPass    = "p@ss:w/rd% #1 x"
	loginUserEnc = "me%40corp%3Ax"
	loginPassEnc = "p%40ss%3Aw%2Frd%25%20%231%20x"
)

func clearProxyEnv(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"} {
		t.Setenv(k, "")
	}
	sysCache.at, sysCache.p = farFuture, Proxy{}
	t.Cleanup(func() { sysCache.at = zero })
}

// fakeHTTPProxy is an HTTP proxy that carries a request only with the
// user and password given, answering 407 otherwise.
func fakeHTTPProxy(t *testing.T, user, pass string) *httptest.Server {
	t.Helper()
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != want {
			w.Header().Set("Proxy-Authenticate", `Basic realm="fake"`)
			http.Error(w, "proxy login refused", http.StatusProxyAuthRequired)
			return
		}
		io.WriteString(w, "carried "+r.URL.String())
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Bun, which the plugin host's fetches and Claude Code run on, signs in
// to an HTTP proxy with the same login: it decodes the userinfo as Go
// does. Run when a bun is at hand ($MAGPIE_BUN or on PATH).
func TestBunProxyLoginWithReservedCharacters(t *testing.T) {
	bun := os.Getenv("MAGPIE_BUN")
	if bun == "" {
		bun, _ = exec.LookPath("bun")
	}
	if bun == "" {
		t.Skip("no bun")
	}
	p := fakeHTTPProxy(t, loginUser, loginPass)
	proxy := "http://" + loginUserEnc + ":" + loginPassEnc + "@" + strings.TrimPrefix(p.URL, "http://")
	js := `console.log(await (await fetch("http://vendor.example/x", { proxy: process.env.P })).text())`
	cmd := exec.Command(bun, "-e", js)
	cmd.Env = append(os.Environ(), "P="+proxy)
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "carried http://vendor.example/x" {
		t.Fatalf("bun through the HTTP proxy: %v %s", err, out)
	}
}
