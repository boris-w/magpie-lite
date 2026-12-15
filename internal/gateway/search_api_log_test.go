package gateway

import (
	"context"
	"testing"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/usage"
)

func searchRows(t *testing.T) ([]usage.Record, string) {
	t.Helper()
	all, text := loggedRows(t)
	var out []usage.Record
	for _, r := range all {
		if r.Source == usage.SourceSearch {
			out = append(out, r)
		}
	}
	return out, text
}

// A plan's own search service (Kimi Code's here, WorkBuddy's in
// TestWorkBuddyPluginSearches) writes the same row, under the plan's
// provider (#3528).
func TestOwnSearchIsLogged(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	setHome(t, t.TempDir())
	kimi := newKimiPlan(t)
	p := provider.Provider{ID: "kimi", Name: "Kimi Code", Preset: "kimi-code-cn", Key: "sk-kimi", Chat: kimi.URL + "/coding/v1", Models: []string{"kimi-for-coding"}}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(searchingOn(context.Background(), p), searchForKey{}, &CallFor{Agent: "claude"})
	const query = "latest go"
	if _, _, err := New().ownSearch(ctx, p, query); err != nil {
		t.Fatal(err)
	}
	kimi.mu.Lock()
	kimi.broken = true
	kimi.mu.Unlock()
	New().ownSearch(ctx, p, query)
	rows, _ := searchRows(t)
	if len(rows) != 2 {
		t.Fatalf("%d rows: %+v", len(rows), rows)
	}
	for _, r := range rows {
		if r.Provider != "kimi" || r.Requested != "Kimi Code" || r.Host != provider.HostOf(kimi.URL) || r.Agent != "claude" || r.Kind != "web_search" {
			t.Errorf("row %+v", r)
		}
	}
	if rows[0].Status != 200 || rows[0].Failed() || !rows[1].Failed() {
		t.Errorf("outcomes %+v", rows)
	}
}
