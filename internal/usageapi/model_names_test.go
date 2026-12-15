package usageapi

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/usage"
)

// A request keeps the remote's whole model id. Two providers there may
// give it the same name, even though they have separate rows (#10184).
func TestLedgerNamesRemoteUpstreams(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	p := provider.Provider{ID: "remote", Name: "Remote", Preset: provider.RemoteMagpiePreset, Chat: "http://192.0.2.1:3425/v1", Key: "test"}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	models := []catalog.Model{
		{ID: "a/model-x", Name: "Model X", By: "Relay A"},
		{ID: "b/model-x", Name: "Model X", By: "Relay B"},
		{ID: "older/model-y", Name: "Model Y"},
	}
	if err := catalog.SaveLive(p.ID, p.Chat, models); err != nil {
		t.Fatal(err)
	}
	for i, m := range models {
		usage.Append(usage.Record{Time: time.Now().Add(-time.Duration(i+1) * time.Minute), Agent: "codex", Provider: p.ID, Model: m.ID, Status: 200, Input: 10, Output: 2})
	}
	for _, on := range []bool{false, true, false} {
		p.UpstreamProviders = on
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
		page := LedgerPage(usage.All, usage.Filter{}, 0, 100)
		if len(page.By["modelAt"]) != len(models) {
			t.Fatalf("model rows: %+v", page.By["modelAt"])
		}
		want := map[string]string{}
		for _, m := range models {
			label := m.Name + " · Remote"
			if on && m.By != "" {
				label += " › " + m.By
			}
			want[usage.ModelAtKey(p.ID, m.ID)] = label
		}
		for _, row := range page.By["modelAt"] {
			if row.Name != want[row.ID] || row.Calls != 1 {
				t.Errorf("upstream names %v, %s: got %q (%d calls), want %q (1 call)", on, row.ID, row.Name, row.Calls, want[row.ID])
			}
		}
	}
}
