package gateway

import (
	"context"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/netproxy"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// Each of a provider's keys goes through its own proxy (Beyfish_Wang on
// X: 不同 key 走不同的代理): of three keys, the first through the proxy it
// names, the second direct though the provider and Settings both name one,
// and the third, following the provider's, through the provider's — a turn
// moved over all three by the first two's 429s. A key removed takes its
// proxy with it, and a key's ftp:// proxy is refused.
func TestKeyProxy(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"} {
		t.Setenv(k, "")
	}
	restingUntil.Lock()
	restingUntil.m = map[string]time.Time{}
	restingUntil.Unlock()
	type seen struct {
		mu   sync.Mutex
		keys []string
	}
	// each stands in for the vendor, or for a proxy in front of it: it
	// notes the key, and answers k-3 alone
	var own, provs, global, vendor seen
	var servers []*httptest.Server
	for _, x := range []*seen{&own, &provs, &global, &vendor} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.ReadAll(r.Body)
			key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			x.mu.Lock()
			x.keys = append(x.keys, key)
			x.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			if key != "k-3" {
				w.WriteHeader(429)
				io.WriteString(w, `{"error":{"type":"rate_limit_error","message":"rate limited"}}`)
				return
			}
			io.WriteString(w, `{"id":"from-`+key+`","choices":[]}`)
		}))
		t.Cleanup(s.Close)
		servers = append(servers, s)
	}
	ownProxy, provProxy, globalProxy, backend := servers[0], servers[1], servers[2], servers[3]
	// the vendor at a name no proxy stands in front of (loopback never goes
	// through one): dialled directly, vendor.test is the backend
	var d net.Dialer
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		if host, _, _ := net.SplitHostPort(addr); strings.HasSuffix(host, ".test") {
			addr = backend.Listener.Addr().String()
		}
		return d.DialContext(ctx, network, addr)
	}
	st := settings.Load()
	st.Proxy = globalProxy.URL
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	p := provider.Provider{ID: "relay", Name: "Relay", Chat: "http://vendor.test/v1", Models: []string{"m1"}, Key: "k-1",
		Keys: []provider.KeyAccount{{Key: "k-2"}, {Key: "k-3"}}, Proxy: provProxy.URL}
	p.AccountProxies = map[string]string{provider.KeyID("k-2"): "ftp://10.0.0.1:21"}
	if err := provider.Save(p); err == nil {
		t.Fatal("a key's ftp:// proxy was taken")
	}
	p.AccountProxies = map[string]string{provider.KeyID("k-1"): " " + ownProxy.URL + " ", provider.KeyID("k-2"): "direct", provider.KeyID("k-3"): "", "gone": ownProxy.URL}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	got, _ := provider.Find("relay")
	if want := map[string]string{provider.KeyID("k-1"): ownProxy.URL, provider.KeyID("k-2"): "direct"}; !maps.Equal(got.AccountProxies, want) {
		t.Fatalf("kept %v, want %v", got.AccountProxies, want)
	}

	s := New()
	s.client = &http.Client{Transport: netproxy.Dispatch(&http.Transport{Proxy: netproxy.Func, DialContext: dial, ResponseHeaderTimeout: 10 * time.Second})}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"relay/m1","messages":[{"role":"user","content":"hi"}]}`)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "from-k-3") {
		t.Fatalf("turn: %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range []struct {
		name string
		x    *seen
		want []string
	}{{"own", &own, []string{"k-1"}}, {"vendor", &vendor, []string{"k-2"}}, {"provider's", &provs, []string{"k-3"}}, {"global", &global, nil}} {
		if !slices.Equal(c.x.keys, c.want) {
			t.Fatalf("%s proxy was sent %v, want %v", c.name, c.x.keys, c.want)
		}
	}

	// the first key removed: its proxy goes with it
	if err := provider.RemoveKey("relay", provider.KeyID("k-1")); err != nil {
		t.Fatal(err)
	}
	if got, _ = provider.Find("relay"); !maps.Equal(got.AccountProxies, map[string]string{provider.KeyID("k-2"): "direct"}) {
		t.Fatalf("after removing k-1: %v", got.AccountProxies)
	}
}
