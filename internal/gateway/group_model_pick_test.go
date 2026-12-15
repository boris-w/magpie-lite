package gateway

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/filememo"
	"github.com/yetone/magpie/internal/provider"
)

// A decision model is never in the catalog, picked or not: a decision
// group keeps one whose provider has picks (#3911's check passes it by).
func TestDecisionGroupKeepsAPickedDecider(t *testing.T) {
	fresh(t)
	for _, p := range []provider.Provider{
		{ID: "ja", Name: "JA", Key: "ka", Decide: "http://127.0.0.1:1/v1", Models: []string{"jev-latest"}},
		{ID: "jb", Name: "JB", Key: "kb", Decide: "http://127.0.0.1:1/v1"},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := provider.SaveGroup(provider.Group{ID: "jevs", Name: "Jevs", Members: []string{"ja/jev-latest", "jb/jev-latest"}}); err != nil {
		t.Fatal(err)
	}
	if _, ms, ok := provider.FindGroup("group/jevs"); !ok || len(ms) != 2 {
		t.Fatalf("jevs' members: %v %v", ok, ms)
	}
}

// #10239 (wyf9661): a provider with no manual picks whose fetched live model
// list does not contain a group member must be skipped by routing groups and
// ResolveRoute, matching the CLI's "not served now, skipped", while direct
// requests and providers with no fetched live list still route and a future
// refresh that restores the model brings the member back.
func TestGroupSkipsModelDroppedFromLiveList(t *testing.T) {
	writeLive := func(t *testing.T, id string, models ...string) {
		t.Helper()
		p := catalog.LivePath(id)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		b.WriteString(`{"models":[`)
		for i, m := range models {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(`{"id":"` + m + `"}`)
		}
		b.WriteString(`]}`)
		if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		filememo.Forget()
	}

	for _, routing := range []string{provider.Weighted, provider.Ordered, provider.Rotate} {
		t.Run(routing, func(t *testing.T) {
			fresh(t)
			relayC, relayB := &keyed{}, &keyed{}
			serveOn(t, "relay-c", "kc", nil, relayC)
			serveOn(t, "relay-b", "kb", nil, relayB)
			writeLive(t, "relay-c", "model-x2", "model-x-luna")
			writeLive(t, "relay-b", "model-x")

			g := provider.Group{
				ID:      "auto-model-x",
				Name:    "Model X",
				Members: []string{"relay-c/model-x", "relay-b/model-x"},
				Routing: routing,
			}
			if routing == provider.Weighted {
				g.Weights = map[string]int{"relay-c/model-x": 1000, "relay-b/model-x": 1}
			}
			if err := provider.SaveGroup(g); err != nil {
				t.Fatal(err)
			}

			if _, _, ok := provider.ResolveRoute("relay-c/model-x"); ok {
				t.Fatal("ResolveRoute(relay-c/model-x) = true, want false while live list lacks model-x")
			}
			if _, ms, ok := provider.FindGroup("group/auto-model-x"); !ok || len(ms) != 1 || ms[0].Provider.ID != "relay-b" {
				t.Fatalf("FindGroup = ok=%v ms=%+v, want only relay-b/model-x", ok, ms)
			}
			plan := PlanGroup(g)
			for _, row := range plan.Rows {
				if row.Provider == "relay-c" {
					t.Fatalf("PlanGroup still includes dead member relay-c: %+v", plan.Rows)
				}
			}

			for range 4 {
				code, body := postAs(t, New(), "", `{"model":"group/auto-model-x","messages":[{"role":"user","content":"hi"}]}`)
				if code != 200 || !strings.Contains(body, "from kb") {
					t.Fatalf("group/auto-model-x with relay-c dropped: %d %s", code, body)
				}
			}
			if len(relayC.tried) != 0 || len(relayB.tried) != 4 {
				t.Fatalf("relay-c tried %v, relay-b tried %v", relayC.tried, relayB.tried)
			}

			// Direct explicit request to relay-c/model-x still goes through resolveIn.
			code, body := postAs(t, New(), "", `{"model":"relay-c/model-x","messages":[{"role":"user","content":"hi"}]}`)
			if code != 200 || !strings.Contains(body, "from kc") {
				t.Fatalf("direct relay-c/model-x: %d %s", code, body)
			}

			// When relay-c's live list restores model-x, it rejoins the group automatically.
			writeLive(t, "relay-c", "model-x", "model-x2")
			if _, ms, ok := provider.FindGroup("group/auto-model-x"); !ok || len(ms) != 2 {
				t.Fatalf("after relist, FindGroup = ok=%v len=%d, want 2", ok, len(ms))
			}
			if _, _, ok := provider.ResolveRoute("relay-c/model-x"); !ok {
				t.Fatal("ResolveRoute(relay-c/model-x) = false after live list restored model-x")
			}
		})
	}

	// A provider with no fetched live list (and no picks) still routes unlisted
	// group members (#2642).
	t.Run("no live list keeps unlisted member", func(t *testing.T) {
		fresh(t)
		nolist := &keyed{}
		serveOn(t, "nolist", "kn", nil, nolist)
		if err := provider.SaveGroup(provider.Group{ID: "plain", Name: "Plain", Members: []string{"nolist/unlisted"}}); err != nil {
			t.Fatal(err)
		}
		code, body := postAs(t, New(), "", `{"model":"group/plain","messages":[{"role":"user","content":"hi"}]}`)
		if code != 200 || !strings.Contains(body, "from kn") {
			t.Fatalf("group/plain with no live list: %d %s", code, body)
		}
	})
}
