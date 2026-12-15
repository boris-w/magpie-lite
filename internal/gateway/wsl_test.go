package gateway

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// fakeWSLNet makes nets the WSL networks Windows has an address on.
func fakeWSLNet(t *testing.T, cidrs ...string) {
	t.Helper()
	var nets []*net.IPNet
	for _, c := range cidrs {
		ip, n, err := net.ParseCIDR(c)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		nets = append(nets, n)
	}
	old := WSLNets
	WSLNets = func() []*net.IPNet { return nets }
	t.Cleanup(func() { WSLNets = old })
}

// zaidu259434 on X: Codex in a WSL distro under NAT, pointed at Windows'
// address on the WSL network (172.17.32.1), failed to connect with
// sharing off. A request that reaches that address from the WSL network
// with the WSL key is served as one from this computer, its key the
// gateway's token (with the agent's id when the key has one); without the
// key, from elsewhere, or at another of this computer's addresses, it is
// judged as one from another machine and refused while magpie isn't
// shared.
func TestWSLCallerServedWithSharingOff(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	fakeWSLNet(t, "172.17.32.1/20")
	key := WSLKey()
	if !strings.HasPrefix(key, wslKeyPrefix) || strings.HasPrefix(key, Token) {
		t.Fatalf("key %q", key)
	}
	if fi, err := os.Stat(wslKeyPath()); err != nil || fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("key file: %v %v", fi, err)
	}
	var seen *http.Request
	h := lanGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = r }))
	call := func(from, at string, set func(*http.Request)) (int, string) {
		seen = nil
		r := httptest.NewRequest("POST", "http://172.17.32.1:3425/v1/responses", nil)
		r.RemoteAddr = from
		ip, port, _ := net.SplitHostPort(at)
		p := 0
		for _, c := range port {
			p = p*10 + int(c-'0')
		}
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(ip), Port: p}))
		if set != nil {
			set(r)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	bearer := func(v string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+v) }
	}
	const distro, win = "172.17.38.240:51000", "172.17.32.1:3425"

	if code, body := call(distro, win, bearer(key)); code != 200 || seen == nil {
		t.Fatalf("WSL key: %d %s", code, body)
	}
	if !local(seen) || seen.Header.Get("Authorization") != "Bearer "+Token {
		t.Errorf("served as %s with %q", seen.RemoteAddr, seen.Header.Get("Authorization"))
	}
	if code, _ := call(distro, win, bearer(key+"-codex")); code != 200 || agentOf(seen) != "codex" {
		t.Errorf("WSL key for codex: %d, agent %q", code, agentOf(seen))
	}
	if code, _ := call(distro, win, func(r *http.Request) { r.Header.Set("x-api-key", key) }); code != 200 || seen.Header.Get("x-api-key") != Token {
		t.Errorf("x-api-key: %d", code)
	}
	for name, c := range map[string]struct {
		from, at string
		set      func(*http.Request)
	}{
		"no key":            {distro, win, nil},
		"the token":         {distro, win, bearer(Token)},
		"a wrong key":       {distro, win, bearer(key[:len(key)-1] + "x")},
		"the key, extended": {distro, win, bearer(key + "x")},
		"another network":   {"192.168.1.20:5000", win, bearer(key)},
		"another address":   {distro, "192.168.1.5:3425", bearer(key)},
	} {
		if code, body := call(c.from, c.at, c.set); code != http.StatusForbidden || !strings.Contains(body, "isn't shared") {
			t.Errorf("%s: %d %s, want refused as another machine's", name, code, body)
		}
	}
}

// H1_B1_K1 on X: a firewall kept WSL off vEthernet (WSL), and the distro
// reached Windows at its LAN address instead. At such a WSL via the WSL
// key is served from Windows' own address (a NATed distro's connection
// comes from there) or a WSL network, and refused from the LAN; an
// address that is no via is judged as before.
func TestWSLViaCallerServed(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	fakeWSLNet(t, "172.17.32.1/20")
	oldVia := WSLVia
	WSLVia = func() []net.IP { return []net.IP{net.ParseIP("10.0.0.132")} }
	t.Cleanup(func() { WSLVia = oldVia })
	key := WSLKey()
	served := false
	h := lanGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { served = local(r) }))
	call := func(from, at string) int {
		served = false
		r := httptest.NewRequest("POST", "http://"+at+"/v1/responses", nil)
		r.RemoteAddr = from
		ip, _, _ := net.SplitHostPort(at)
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(ip), Port: 3425}))
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, c := range []struct {
		from, at string
		ok       bool
	}{
		{"10.0.0.132:51000", "10.0.0.132:3425", true},     // NATed from the distro
		{"172.17.38.240:51000", "10.0.0.132:3425", true},  // from the WSL network
		{"10.0.0.20:51000", "10.0.0.132:3425", false},     // another machine on the LAN
		{"10.0.0.132:51000", "10.0.0.133:3425", false},    // an address that is no via
		{"172.17.38.240:51000", "172.17.32.1:3425", true}, // the WSL network, as before
	} {
		code := call(c.from, c.at)
		if (code == 200 && served) != c.ok {
			t.Errorf("%s to %s: %d served as local %v, want %v", c.from, c.at, code, served, c.ok)
		}
	}
}

// CyberCaius on Discord: Claude Desktop on Windows, its Code tab with WSL
// as its host, every turn 403 "magpie isn't shared on the local network".
// Desktop hands such a session its profile's loopback address and key,
// and the distro's relay leads that address to Windows' on the WSL
// network. Desktop's key is now the WSL key with its id after it
// (agent.desktopKey): from WSL that is served as Desktop's, and from
// loopback, where Desktop's own chats send it, too, counted as Desktop's
// as its old TokenFor was. Desktop's old key, the shared
// TokenFor("claude-desktop"), stays refused from WSL, as anything is
// without the WSL key (a Docker container shares that network), and the
// refusal now says why.
func TestDesktopWSLKeyFromWSLAndLoopback(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	fakeWSLNet(t, "172.17.32.1/20")
	key := WSLKey()
	var seen *http.Request
	h := lanGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = r }))
	call := func(from, at, auth string) (int, string) {
		seen = nil
		host, _, _ := net.SplitHostPort(at)
		r := httptest.NewRequest("POST", "http://"+at+"/v1/messages?beta=true", nil)
		r.RemoteAddr = from
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(host), Port: 3425}))
		if auth != "" {
			r.Header.Set("Authorization", "Bearer "+auth)
		}
		r.Header.Set("User-Agent", "claude-cli/2.1.200 (external, claude-desktop)")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	const distro, win, lo = "172.17.38.240:51000", "172.17.32.1:3425", "127.0.0.1:3425"
	desktop := key + "-claude-desktop"

	if code, body := call(distro, win, desktop); code != 200 || seen == nil {
		t.Fatalf("Desktop's key from WSL: %d %s", code, body)
	}
	if !local(seen) || seen.Header.Get("Authorization") != "Bearer "+TokenFor("claude-desktop") || agentOf(seen) != "claude-desktop" {
		t.Errorf("from WSL served as %s with %q, agent %q", seen.RemoteAddr, seen.Header.Get("Authorization"), agentOf(seen))
	}
	if code, body := call("127.0.0.1:52000", lo, desktop); code != 200 || seen == nil {
		t.Fatalf("Desktop's key on loopback: %d %s", code, body)
	}
	if seen.Header.Get("Authorization") != "Bearer "+TokenFor("claude-desktop") || agentOf(seen) != "claude-desktop" {
		t.Errorf("on loopback %q, agent %q", seen.Header.Get("Authorization"), agentOf(seen))
	}
	// a key of the form that isn't this computer's is left as sent
	if code, _ := call("127.0.0.1:52000", lo, "wsl-0000000000000000000000-claude-desktop"); code != 200 || seen.Header.Get("Authorization") != "Bearer wsl-0000000000000000000000-claude-desktop" {
		t.Errorf("another WSL key on loopback: %d %q", code, seen.Header.Get("Authorization"))
	}
	for name, auth := range map[string]string{
		"no key":                  "",
		"Desktop's shared token":  TokenFor("claude-desktop"),
		"the token":               Token,
		"another computer's key":  "wsl-0000000000000000000000-claude-desktop",
		"the key, a letter wrong": key[:len(key)-1] + "x-claude-desktop",
	} {
		code, body := call(distro, win, auth)
		if code != http.StatusForbidden || !strings.Contains(body, "isn't shared") || !strings.Contains(body, "WSL key") || !strings.Contains(body, "Claude Desktop") {
			t.Errorf("%s from WSL: %d %s, want refused, saying why", name, code, body)
		}
	}
	// from the LAN, the answer is as before
	if code, body := call("192.168.1.20:5000", "192.168.1.5:3425", desktop); code != http.StatusForbidden || strings.Contains(body, "WSL") {
		t.Errorf("from the LAN: %d %s", code, body)
	}
}

// mrchi110108 on X (#10253): with Settings → Network and sharing →
// Advanced → Require a key on this computer on, Claude Desktop on Windows
// was given the local key's form, which its Code tab's WSL sessions send
// from the distro, where only the WSL key gets in. Desktop holds one key
// for both places, so the WSL key's form is a key on loopback too while
// one is asked here: Desktop's own chats pass with it, from WSL as well,
// as the token naming Desktop. A key of that form that isn't this
// computer's, or Desktop's shared token, is still refused on loopback.
func TestDesktopWSLKeyWhileAKeyIsAskedHere(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	t.Setenv("MAGPIE_TRUST_PROXY", "")
	t.Setenv("MAGPIE_PUBLIC_URL", "")
	fakeWSLNet(t, "172.17.32.1/20")
	key := WSLKey()
	setKeyHere(t, true)
	var seen *http.Request
	h := lanGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = r }))
	call := func(from, at, auth string) (int, string) {
		seen = nil
		host, _, _ := net.SplitHostPort(at)
		r := httptest.NewRequest("POST", "http://"+at+"/v1/messages?beta=true", nil)
		r.RemoteAddr = from
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(host), Port: 3425}))
		if auth != "" {
			r.Header.Set("Authorization", "Bearer "+auth)
		}
		r.Header.Set("User-Agent", "claude-cli/2.1.200 (external, claude-desktop)")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	const distro, win, lo = "172.17.38.240:51000", "172.17.32.1:3425", "127.0.0.1:3425"
	desktop := key + "-claude-desktop"
	for _, c := range []struct{ name, from, at string }{
		{"on loopback", "127.0.0.1:52000", lo},
		{"from WSL", distro, win},
	} {
		if code, body := call(c.from, c.at, desktop); code != 200 || seen == nil {
			t.Fatalf("Desktop's WSL key %s, a key asked here: %d %s", c.name, code, body)
		}
		if seen.Header.Get("Authorization") != "Bearer "+TokenFor("claude-desktop") || agentOf(seen) != "claude-desktop" {
			t.Errorf("%s served with %q, agent %q", c.name, seen.Header.Get("Authorization"), agentOf(seen))
		}
	}
	// the local key's form still passes on loopback, and never from WSL
	lk := LocalKey() + "-claude-desktop"
	if code, body := call("127.0.0.1:52000", lo, lk); code != 200 {
		t.Errorf("the local key on loopback: %d %s", code, body)
	}
	if code, body := call(distro, win, lk); code != http.StatusForbidden || !strings.Contains(body, "WSL key") {
		t.Errorf("the local key from WSL: %d %s, want refused", code, body)
	}
	for name, auth := range map[string]string{
		"no key":                  "",
		"Desktop's shared token":  TokenFor("claude-desktop"),
		"another computer's key":  "wsl-0000000000000000000000-claude-desktop",
		"the key, a letter wrong": key[:len(key)-1] + "x-claude-desktop",
	} {
		if code, body := call("127.0.0.1:52000", lo, auth); code != http.StatusUnauthorized || !strings.Contains(body, "asks a key") {
			t.Errorf("%s on loopback, a key asked here: %d %s, want refused", name, code, body)
		}
	}
}
