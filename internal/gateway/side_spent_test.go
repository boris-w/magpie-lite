package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// searchFake is an Anthropic API that searches, answering each key with
// what it found; the keys it was asked with are kept.
type searchFake struct {
	mu    sync.Mutex
	asked []string
}

func (f *searchFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	io.Copy(io.Discard, r.Body)
	f.mu.Lock()
	f.asked = append(f.asked, r.Header.Get("X-Api-Key"))
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-haiku-5-5","content":[{"type":"text","text":"Go 1.27.1 is out: https://go.dev/doc/devel/release"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
}

func (f *searchFake) keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

// The web search magpie runs for a model that can't is a side request of
// the same kind: the searcher it picks has allowance left, and one out of
// it isn't asked, the next searcher or the search APIs searching instead.
func TestSearcherPassesOverOneOut(t *testing.T) {
	fresh(t)
	f := &searchFake{}
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)
	hosts := searchHosts[provider.Anthropic]
	searchHosts[provider.Anthropic] = append(slices.Clone(hosts), provider.HostOf(up.URL))
	t.Cleanup(func() { searchHosts[provider.Anthropic] = hosts })
	for _, id := range []string{"first", "second"} {
		if err := provider.Save(provider.Provider{ID: id, Name: id, Anthropic: up.URL, Key: id + "-key", Models: []string{"claude-haiku-5-5"}}); err != nil {
			t.Fatal(err)
		}
		if err := catalog.SaveLive(id, up.URL, []catalog.Model{{ID: "claude-haiku-5-5"}}); err != nil {
			t.Fatal(err)
		}
	}
	windows := map[string]provider.Allowance{}
	keyWindows(t, windows)
	first, _, ok := autoSearcher()
	if !ok {
		t.Fatal("no searcher")
	}
	other := "second"
	if first.ID == "second" {
		other = "first"
	}
	windows[first.ID+"-key"] = week(100, time.Now().Add(time.Hour))
	if p, _, ok := autoSearcher(); !ok || p.ID != other {
		t.Fatalf("autoSearcher = %q with %s used up", p.ID, first.ID)
	}
	said, _, err := New().webSearch(context.Background(), "latest go")
	if err != nil || !strings.Contains(said, "Go 1.27.1") {
		t.Fatalf("search: %q %v", said, err)
	}
	if got := f.keys(); slices.Contains(got, first.ID+"-key") || !slices.Contains(got, other+"-key") {
		t.Fatalf("asked with %q", got)
	}

	// both out: magpie still offers its search, and asks neither
	windows[other+"-key"] = week(100, time.Now().Add(time.Hour))
	if !canSearch() {
		t.Fatal("search no longer offered with its searchers out for now")
	}
	before := len(f.keys())
	if _, _, err := New().webSearch(context.Background(), "latest go"); err == nil || !strings.Contains(err.Error(), "out of its allowance") {
		t.Fatalf("both out: %v", err)
	}
	if n := len(f.keys()); n != before {
		t.Fatalf("a searcher out of allowance was asked: %q", f.keys()[before:])
	}
}
