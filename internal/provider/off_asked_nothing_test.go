package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
)

// ChangQiu on Discord: a provider switched off long ago was still asked.
// A key added to a provider switched off isn't given its own list: the
// vendor is asked nothing.
func TestPrefillAsksNoProviderSwitchedOff(t *testing.T) {
	prefillHome(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = rw.Write([]byte(groupAll))
	}))
	t.Cleanup(srv.Close)
	if err := Save(Provider{ID: "relay", Name: "Relay", Chat: srv.URL + "/v1", Key: "sk-all", Off: true,
		Keys: []KeyAccount{{Key: "sk-new"}}}); err != nil {
		t.Fatal(err)
	}
	if n := PrefillNewKeys(context.Background(), map[string]map[string]bool{}); n != 0 || hits.Load() != 0 {
		t.Fatalf("switched off: %d keys given a list, the vendor asked %d times", n, hits.Load())
	}
	// the same provider on is asked: the test can tell
	if err := SetOff("relay", false); err != nil {
		t.Fatal(err)
	}
	PrefillNewKeys(context.Background(), map[string]map[string]bool{})
	if hits.Load() == 0 {
		t.Fatal("switched on, the vendor was never asked")
	}
}

// Refreshing every list (the GUI's Refresh, `magpie sync`) asks no
// provider switched off, and keeps its list; one on is asked.
func TestRefreshListsAsksNoProviderSwitchedOff(t *testing.T) {
	prefillHome(t)
	var off, on atomic.Int32
	vendor := func(n *atomic.Int32) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			n.Add(1)
			_, _ = rw.Write([]byte(groupAll))
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	offSrv, onSrv := vendor(&off), vendor(&on)
	for _, p := range []Provider{
		{ID: "gone", Name: "Gone", Chat: offSrv.URL + "/v1", Key: "sk-gone", Off: true},
		{ID: "here", Name: "Here", Chat: onSrv.URL + "/v1", Key: "sk-here"},
	} {
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
	}
	got := RefreshLists(context.Background())
	if off.Load() != 0 {
		t.Fatalf("the provider switched off was asked %d times", off.Load())
	}
	if on.Load() == 0 || !slices.Equal(got, []Listed{{"here", 3, nil}}) {
		t.Fatalf("RefreshLists = %v, the one on asked %d times", got, on.Load())
	}
}
