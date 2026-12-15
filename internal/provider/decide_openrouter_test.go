package provider

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/catalog"
)

// fakeOpenRouter answers for openrouter.ai: its chat models at /models,
// Jev Router among them, its decision models at
// /models?output_modalities=decisions, and System One at /systemone.
func fakeOpenRouter(t *testing.T) (asked func() []string, lists func() int) {
	t.Helper()
	var mu sync.Mutex
	var models []string
	decisions := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/models":
			if r.URL.Query().Get("output_modalities") == "decisions" {
				mu.Lock()
				decisions++
				mu.Unlock()
				w.Write([]byte(`{"data":[{"id":"perplexity/pplx-decider-v1-27b","context_length":262144,"architecture":{"input_modalities":["text","image"],"output_modalities":["decisions"]}},{"id":"liquid/d1","context_length":65536,"architecture":{"input_modalities":["text"]}},{"id":"~typesafe/jev-latest","context_length":32000,"architecture":{"input_modalities":["text"]}}]}`))
				return
			}
			w.Write([]byte(`{"data":[{"id":"openai/gpt-5","context_length":400000},{"id":"typesafe/jev-router","context_length":1000000}]}`))
		case "/api/v1/systemone":
			var q struct{ Model string }
			json.NewDecoder(r.Body).Decode(&q)
			mu.Lock()
			models = append(models, q.Model)
			mu.Unlock()
			w.Write([]byte(`{"answers":{"ok":{"type":"noul","noul":0.9}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	addr := srv.Listener.Addr().String()
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, addr)
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	old := http.DefaultClient.Transport
	http.DefaultClient.Transport = tr
	t.Cleanup(func() { http.DefaultClient.Transport = old })
	return func() []string {
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(models)
		}, func() int {
			mu.Lock()
			defer mu.Unlock()
			return decisions
		}
}

// A System One provider at OpenRouter added by hand, with no list URL,
// gets OpenRouter's decision models, not Jev Router alone; and one whose
// list was fetched before magpie kept windows and input is fetched again
// when lists are (ARNO: they showed neither).
func TestOpenRouterDecisionListRefreshed(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	_, lists := fakeOpenRouter(t)

	bare := Provider{ID: "or-s1", Name: "OpenRouter S1", Key: "k", Decide: "https://openrouter.ai/api/v1"}
	if err := Save(bare); err != nil {
		t.Fatal(err)
	}
	ms, err := bare.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range ms {
		ids = append(ids, m.ID)
	}
	if !slices.Equal(ids, []string{"perplexity/pplx-decider-v1-27b", "liquid/d1", "~typesafe/jev-latest"}) {
		t.Fatalf("decision models: %v", ids)
	}

	old := Provider{ID: "or-s2", Name: "OpenRouter S2", Key: "k", Decide: "https://openrouter.ai/api/v1",
		ModelsURL: "https://openrouter.ai/api/v1/models?output_modalities=decisions"}
	if err := Save(old); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("or-s2", old.Decide, []catalog.Model{{ID: "perplexity/pplx-decider-v1-27b"}, {ID: "liquid/d1"}}); err != nil {
		t.Fatal(err)
	}
	before := lists()
	FetchNew(10 * time.Second)
	if lists() == before {
		t.Fatal("the old list wasn't fetched again")
	}
	p, err := Find("or-s2")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range p.Available() {
		if m.ID == "perplexity/pplx-decider-v1-27b" && (ListedWindow(m) != 262144 || !m.Images) {
			t.Fatalf("pplx-decider: %+v", m)
		}
	}
	// fetched now, it isn't fetched again at the next start
	before = lists()
	newFetches.Lock()
	clear(newFetches.m)
	newFetches.Unlock()
	FetchNew(10 * time.Second)
	if lists() != before {
		t.Fatal("a list with its facts was fetched again")
	}
}
