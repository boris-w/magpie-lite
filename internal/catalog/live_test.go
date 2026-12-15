package catalog

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEndpointAPIs(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
	}{
		{[]string{"/messages"}, "anthropic"},
		{[]string{"/v1/messages", "/chat/completions", "ws:/responses", "/responses"}, "anthropic,chat,responses"},
		{[]string{"/v1/chat/completions/", "/chat/completions"}, "chat"},
		{[]string{"/embeddings"}, ""},
		{nil, ""},
	} {
		if got := strings.Join(EndpointAPIs(c.in), ","); got != c.want {
			t.Errorf("%v: %q", c.in, got)
		}
	}
}

// Another magpie's list tells each model's price (magpie_price), tiers
// and all; one no vendor could charge is not taken, and a list without
// one leaves the model unpriced.
func TestLiveMagpiePrice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[
			{"id":"a/priced","magpie_price":{"input":3,"output":12,"cache_read":0.3,"cache_write":3.75,"tiers":[{"above":200000,"input":6,"output":18,"cache_read":0.6,"cache_write":7.5}]}},
			{"id":"a/free","magpie_price":{"input":0,"output":0,"cache_read":0,"cache_write":0}},
			{"id":"a/negative","magpie_price":{"input":-1,"output":12,"cache_read":0,"cache_write":0}},
			{"id":"a/sizeless","magpie_price":{"input":1,"output":2,"cache_read":0,"cache_write":0,"tiers":[{"above":0,"input":2,"output":4}]}},
			{"id":"a/odd","magpie_price":"cheap"},
			{"id":"a/none"}]}`)
	}))
	defer srv.Close()
	ms, err := FetchURL(context.Background(), srv.URL+"/v1/models", "", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*Price{}
	for _, m := range ms {
		got[m.ID] = m.Price
	}
	if p := got["a/priced"]; p == nil || p.Input != 3 || p.CacheWrite != 3.75 || len(p.Tiers) != 1 || p.Tiers[0].Above != 200000 || p.Tiers[0].Output != 18 {
		t.Errorf("priced: %+v", p)
	}
	if p := got["a/free"]; p == nil || p.Input != 0 || p.Output != 0 {
		t.Errorf("a price of nothing, set, is a price: %+v", p)
	}
	for _, id := range []string{"a/negative", "a/none"} {
		if p := got[id]; p != nil {
			t.Errorf("%s: %+v", id, p)
		}
	}
	if len(ms) != 6 {
		t.Errorf("an odd price lost a model: %d of 6", len(ms))
	}
}

// A relay names Gemini's image models for what they are called, not for
// what Google ships: "Nano Banana 2.1" and its spellings draw, though no
// word of Google's own ids is in them (#2071). A model the list says
// nothing of stays in the chat list, where the user marks what it makes
// (#1399).
func TestFetchRelayDrawerNames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[
			{"id":"Nano Banana 2.1"},
			{"id":"nano-banana-pro"},
			{"id":"NanoBanana2"},
			{"id":"gemini-3-pro-image-preview"},
			{"id":"omni_flash-10s"},
			{"id":"claude-sonnet-4-5"}]}`)
	}))
	defer srv.Close()
	ms, err := FetchURL(context.Background(), srv.URL+"/v1/models", "", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	draws, chat := map[string]bool{}, map[string]bool{}
	for _, m := range ms {
		if m.Films {
			t.Errorf("%s: films, which nothing here said", m.ID)
		} else if m.Draws {
			draws[m.ID] = true
		} else {
			chat[m.ID] = true
		}
	}
	for _, id := range []string{"gemini-3-pro-image-preview", "Nano Banana 2.1", "nano-banana-pro", "NanoBanana2"} {
		if !draws[id] {
			t.Errorf("%s: not a drawer", id)
		}
	}
	if !chat["omni_flash-10s"] || !chat["claude-sonnet-4-5"] {
		t.Errorf("the chat list lost a model: omni_flash-10s %v, claude-sonnet-4-5 %v", chat["omni_flash-10s"], chat["claude-sonnet-4-5"])
	}
}

// A vendor row whose "modalities" is a flat string array (["text", "image"])
// or another non-object JSON value must not fail the whole /v1/models list.
func TestFetchNonObjectModalities(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[
			{"id":"flat-with-top-level","modalities":["text","image"],"input_modalities":["text","image"],"output_modalities":["text"]},
			{"id":"flat-only","modalities":["text","image"]},
			{"id":"flat-video","modalities":["text","video"],"output_modalities":["video"]},
			{"id":"odd-string","modalities":"text->text"},
			{"id":"obj-standard","modalities":{"input":["text","image"],"output":["text"]}}
		]}`)
	}))
	defer srv.Close()
	ms, err := FetchURL(context.Background(), srv.URL+"/v1/models", "", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Model{}
	for _, m := range ms {
		byID[m.ID] = m
	}
	if len(byID) != 5 {
		t.Fatalf("got %d models (%+v), want 5", len(byID), ms)
	}
	for _, id := range []string{"flat-with-top-level", "flat-only", "obj-standard"} {
		if !byID[id].Images {
			t.Errorf("%s: Images = false, want true", id)
		}
	}
	if !byID["flat-video"].Films {
		t.Errorf("flat-video: Films = false, want true (top-level output_modalities preserved)")
	}
	if byID["odd-string"].Images {
		t.Errorf("odd-string: Images = true, want false")
	}
}
