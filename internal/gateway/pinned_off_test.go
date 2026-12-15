package gateway

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/provider"
)

// tmr11235 on X, after Test on account… took the accounts that are off
// (af75743be): "用关闭的账号发请求的能力希望暴露给插件也能用". A plugin
// sends with X-Magpie-Account, and a key the user turned off was 404. Now
// it is sent the request alone, by its pin, its id or its name, while
// routing still leaves it out; its failure is the reply and rests nothing.
// A key held to limits is told no, and the vendor isn't asked.
func TestAccountPinnedOffKey(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	v := &keyVendor{bad: map[string]bool{}}
	up := httptest.NewServer(v)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "keyed", Name: "Keyed", Chat: up.URL + "/v1", Models: []string{"m"},
		Key: firstKey, Keys: []provider.KeyAccount{{Key: offKey, Name: "spare", Off: true}}}); err != nil {
		t.Fatal(err)
	}
	s := New()
	id := provider.KeyID(offKey)
	for _, pin := range []string{"keyed/" + id, id, "spare"} {
		v.asked = nil
		if code, body := keyedPost(t, s, "keyed/m", pin); code != 200 || !strings.Contains(body, "from "+offKey) {
			t.Fatalf("pinned %q to the key off: %d %s", pin, code, body)
		}
		if got := v.seen(); !slices.Equal(got, []string{offKey}) {
			t.Fatalf("pinned %q: keys asked %v, want the one off alone", pin, got)
		}
		r := s.trace.routes[len(s.trace.routes)-1]
		if len(r.Order) != 1 || r.Order[0].Who != "spare" || r.Order[0].Kind != "key" {
			t.Fatalf("pinned %q: route order %+v", pin, r.Order)
		}
	}
	// unpinned, routing still leaves it out
	v.asked = nil
	for range 3 {
		if code, body := keyedPost(t, s, "keyed/m", ""); code != 200 || !strings.Contains(body, "from "+firstKey) {
			t.Fatalf("unpinned: %d %s", code, body)
		}
	}
	if got := v.seen(); slices.Contains(got, offKey) {
		t.Fatalf("unpinned requests went to the key off: %v", got)
	}
	// refused, its own 401 is the answer
	v.bad[offKey] = true
	v.asked = nil
	if code, body := keyedPost(t, s, "keyed/m", "keyed/"+id); code != http.StatusUnauthorized || !strings.Contains(body, "Incorrect API key") {
		t.Fatalf("the key off, refused: %d %s", code, body)
	}
	if got := v.seen(); !slices.Equal(got, []string{offKey}) {
		t.Fatalf("keys asked %v, want the one off alone", got)
	}
	delete(v.bad, offKey)
	// limited till a time its vendor named, which rests a key on (the last
	// one left), it rests for nothing: once it is turned on it is asked as
	// any other
	v.limited = map[string]bool{offKey: true}
	v.asked = nil
	if code, body := keyedPost(t, s, "keyed/m", "keyed/"+id); code != http.StatusTooManyRequests || !strings.Contains(body, "Rate limit") {
		t.Fatalf("the key off, limited: %d %s", code, body)
	}
	if got := v.seen(); !slices.Equal(got, []string{offKey}) {
		t.Fatalf("keys asked %v, want the one off alone", got)
	}
	for _, k := range []string{"keyed#" + id, "keyed#" + id + "/m", "keyed", "keyed/m"} {
		if r, ok := restOf(k); ok {
			t.Fatalf("%s rests after the key off was limited: %+v", k, r)
		}
	}
	v.limited = nil
	// a name nothing has is still 404, and asks nobody
	v.asked = nil
	if code, body := keyedPost(t, s, "keyed/m", "nobody"); code != http.StatusNotFound {
		t.Fatalf("pinned to none: %d %s", code, body)
	}
	if got := v.seen(); len(got) != 0 {
		t.Fatalf("asked %v for a pin naming none", got)
	}

	// from the local network: magpie's key held to nothing reaches it; a
	// key held to models is told no
	keys, secrets := newCaller(t, "Owner", "Models")
	if _, err := access.Update("models-key", access.Change{Key: keys[1].ID, Models: []string{"keyed/*"}}); err != nil {
		t.Fatal(err)
	}
	h := lanGuard(s.Handler())
	lan := func(secret string) (int, string) {
		req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"keyed/m","messages":[{"role":"user","content":"ping"}]}`))
		req.RemoteAddr = "192.168.1.9:5000"
		req.Header.Set("Authorization", "Bearer "+secret)
		req.Header.Set(AccountHeader, "keyed/"+id)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	v.asked = nil
	if code, body := lan(secrets[0]); code != 200 || !strings.Contains(body, "from "+offKey) {
		t.Fatalf("a key held to nothing, pinned to the key off: %d %s", code, body)
	}
	v.asked = nil
	if code, body := lan(secrets[1]); code != http.StatusForbidden || !strings.Contains(body, "turned off") {
		t.Fatalf("a held key, pinned to the key off: %d %s", code, body)
	}
	if got := v.seen(); len(got) != 0 {
		t.Fatalf("a held key's pin to the key off asked %v", got)
	}
}
