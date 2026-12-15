package gateway

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

func setKeyHere(t *testing.T, on bool) {
	t.Helper()
	if on && LocalKey() == "" {
		t.Fatal("no local key made")
	}
	if err := settings.SetLocalKey(on); err != nil {
		t.Fatal(err)
	}
	if KeyHere() != on {
		t.Fatalf("KeyHere %v, set %v", KeyHere(), on)
	}
}

// A settings file that can't be read while a key was made is unknown: the
// key is asked, so a computer that turned it on isn't opened by a broken
// file; one that never made a key keeps working.
func TestKeyHereUnreadSettings(t *testing.T) {
	fresh(t)
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	path := settings.Path()
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if KeyHere() {
		t.Fatal("no key ever made, yet one is asked")
	}
	if LocalKey() == "" {
		t.Fatal("no key made")
	}
	if !KeyHere() {
		t.Fatal("a key made and settings unread, yet none is asked")
	}
}

// magpie's own requests to the gateway on loopback carry the local key
// while one is asked here (SelfClient), and never to another address; a
// request that names a key of its own keeps it.
func TestSelfTransportSendsTheKeyHereOnly(t *testing.T) {
	fresh(t)
	var got []string
	next := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		got = append(got, r.URL.Host+" "+r.Header.Get("Authorization"))
		return &http.Response{StatusCode: 200, Body: http.NoBody, Request: r}, nil
	})
	rt := SelfTransport(next)
	do := func(u string, hdr ...string) {
		r, _ := http.NewRequest("GET", u, nil)
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		rt.RoundTrip(r)
	}
	do("http://127.0.0.1:3425/v1/models")
	setKeyHere(t, true)
	k := LocalKey()
	do("http://127.0.0.1:3425/v1/models")
	do("http://localhost:3425/v1/models")
	do("http://[::1]:3425/v1/models")
	do("http://192.168.1.20:3425/v1/models")
	do("https://example.com/v1/models")
	do("http://127.0.0.1:3425/v1/models", "Authorization", "Bearer sk-magpie-mine")
	do("http://127.0.0.1:3425/v1/models", "x-api-key", "mine")
	want := []string{
		"127.0.0.1:3425 ",
		"127.0.0.1:3425 Bearer " + k,
		"localhost:3425 Bearer " + k,
		"[::1]:3425 Bearer " + k,
		"192.168.1.20:3425 ",
		"example.com ",
		"127.0.0.1:3425 Bearer sk-magpie-mine",
		"127.0.0.1:3425 ",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("sent:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// OwnURL is this gateway's port on loopback alone: a server elsewhere on
// this computer, or on another, is never handed the local key.
func TestOwnURLIsTheGatewayOnLoopbackAlone(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "127.0.0.1:3591")
	for u, want := range map[string]bool{
		"http://127.0.0.1:3591/mcp/tools/x": true,
		"http://localhost:3591/mcp":         true,
		"http://[::1]:3591/":                true,
		"http://127.0.0.1:3592/mcp":         false,
		"http://localhost/mcp":              false,
		"http://192.168.1.20:3591/mcp":      false,
		"https://example.com:3591/mcp":      false,
		"ftp://127.0.0.1:3591/":             false,
		"::":                                false,
	} {
		if got := OwnURL(u); got != want {
			t.Errorf("OwnURL(%s) = %v, want %v", u, got, want)
		}
	}
}
