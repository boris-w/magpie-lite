package provider

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
)

func memberIDs(ms []Member) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

// A group of one kind (#5339) has the providers that serve its model under
// exactly its id, in the order they were added, none switched off and none
// the model is disabled on; a model of another name, or of another case,
// is no member. It is in no list of groups and offered to no agent.
func TestKindGroupHoldsTheExactModel(t *testing.T) {
	autolistHome(t)
	lists := map[string][]string{
		"one":   {"chat-x", "embed-1"},
		"two":   {"chat-x", "Embed-1", "embed-1-v2"},
		"three": {"chat-x", "embed-1"},
		"four":  {"chat-x", "embed-1"},
		"five":  {"chat-x", "embed-1"},
	}
	for _, id := range []string{"one", "two", "three", "four", "five"} {
		r := newRelayList(t, lists[id]...)
		p := Provider{ID: id, Name: id, Chat: r.srv.URL + "/v1", Key: "k", Models: []string{"chat-x"}}
		if id == "four" {
			p.Off = true
		}
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
		found, err := Find(id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := found.Fetch(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if err := DisableModels("five/embed-1"); err != nil {
		t.Fatal(err)
	}
	serves := func(p Provider, model string) bool {
		for _, m := range catalog.LiveServing(p.ID, catalog.ServesEmbedding) {
			if m.ID == model {
				return true
			}
		}
		return false
	}
	for _, ref := range []string{"embed-1", "group/" + KindGroupID(catalog.ServesEmbedding, "embed-1")} {
		g, ms, ok := KindGroup(catalog.ServesEmbedding, ref, serves)
		if !ok || g.ID != "auto-embedding:embed-1" || !g.Auto || !slices.Equal(memberIDs(ms), []string{"one/embed-1", "three/embed-1"}) || !slices.Equal(g.Members, memberIDs(ms)) {
			t.Fatalf("%s: %v %v %v", ref, ok, g, memberIDs(ms))
		}
	}
	// a group of another kind's id is not this kind's
	if _, _, ok := KindGroup(catalog.ServesRerank, "group/auto-embedding:embed-1", serves); ok {
		t.Fatal("an embedding group's id made a rerank group")
	}
	if _, ms, ok := KindGroup(catalog.ServesEmbedding, "embed-2", serves); ok {
		t.Fatalf("a model no one serves made a group of %v", memberIDs(ms))
	}
	for _, g := range Groups() {
		if strings.Contains(g.ID, "embed") || strings.Contains(g.ID, ":") {
			t.Fatalf("Groups has %s", g.ID)
		}
	}
	for _, e := range Catalog() {
		if strings.Contains(strings.ToLower(e.ID+e.Model), "embed") {
			t.Fatalf("agents are offered %s", e.ID)
		}
	}
}
