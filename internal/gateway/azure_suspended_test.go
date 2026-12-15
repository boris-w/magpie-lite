package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// Azure's answer to every request while a subscription is disabled for its
// credit spent, and to a wrong key alike (canlee886 on X).
const azureDenied = `{"error":{"code":"401","message":"Access denied due to invalid subscription key or wrong API endpoint. Make sure to provide a valid key for an active subscription and use a correct regional API endpoint for your resource."}}`

// restsUnder is every rest whose key starts with id.
func restsUnder(id string) []Rest {
	restingUntil.Lock()
	var keys []string
	for k := range restingUntil.m {
		if k == id || strings.HasPrefix(k, id+"#") || strings.HasPrefix(k, id+"/") {
			keys = append(keys, k)
		}
	}
	restingUntil.Unlock()
	var out []Rest
	for _, k := range keys {
		if r, ok := restOf(k); ok {
			out = append(out, r)
		}
	}
	return out
}

// azureGroup saves group/sol: the Azure key az first, then a backup bk
// that always answers, and counts the requests each was sent.
func azureGroup(t *testing.T, az http.HandlerFunc) (azHits, bkHits *atomic.Int32) {
	t.Helper()
	azHits, bkHits = new(atomic.Int32), new(atomic.Int32)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/chat/completions") {
			azHits.Add(1)
		}
		az(w, r)
	}))
	t.Cleanup(up.Close)
	bk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bkHits.Add(1)
		servedBy(provider.Chat, "gpt-sol")(w, r)
	}))
	t.Cleanup(bk.Close)
	for _, p := range []provider.Provider{
		{ID: "az", Name: "Azure", Preset: provider.AzurePreset, Key: "az-key", Chat: up.URL + "/openai/v1", Models: []string{"gpt-sol"}},
		{ID: "bk", Name: "Backup", Key: "bk-key", Chat: bk.URL + "/v1", Models: []string{"gpt-sol"}},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := provider.SaveGroup(provider.Group{Name: "Sol", Members: []string{"az/gpt-sol", "bk/gpt-sol"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	return azHits, bkHits
}

func askSol(t *testing.T, s *Server) {
	t.Helper()
	if code, body := postAs(t, s, "", `{"model":"group/sol","messages":[{"role":"user","content":"hi"}]}`); code != 200 {
		t.Fatalf("group/sol answered %d %s", code, body)
	}
}

// A key refused 401 on its first request — mistyped, revoked, another
// resource's — is a bad key, as before: it rests the short backoff and is
// shown refused, never read as a subscription suspended or asked in the
// background for ever.
func TestAzureKeyNeverAnsweredIsABadKey(t *testing.T) {
	fresh(t)
	var lists atomic.Int32
	azureGroup(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			lists.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, azureDenied)
	})
	s := New()
	askSol(t, s)
	rs := restsUnder("az")
	if len(rs) != 1 {
		t.Fatalf("rests %+v, want the key's one", rs)
	}
	if r := rs[0]; r.Why != failOther || r.By != "backoff" || r.Probed || time.Until(r.Until) > longestRetry {
		t.Fatalf("a key never answered, refused 401, rests %+v: not as a bad key", r)
	}
	if probeQueued(rs[0].Key) {
		t.Fatal("a bad key is asked in the background")
	}
	if n := lists.Load(); n != 0 {
		t.Fatalf("a bad key's list asked %d times", n)
	}
}
