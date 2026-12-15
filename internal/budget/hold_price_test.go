package budget

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// holdHome is a home of the test's own with provider relay serving m1 and
// m9, m1 at $1000 a million input tokens and m9 at no price known, and
// cheap serving m2 at $1.
func holdHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	catalog.Reset()
	Forget()
	t.Cleanup(func() { catalog.Reset(); Forget() })
	dear, cheap, zero := 1000.0, 1.0, 0.0
	if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{
		"relay/m1": {Input: &dear, Output: &zero, CacheRead: &zero, CacheWrite: &zero},
		"cheap/m2": {Input: &cheap, Output: &zero, CacheRead: &zero, CacheWrite: &zero},
	}}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []provider.Provider{
		{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m1", "m9"}},
		{ID: "cheap", Name: "Cheap", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m2"}},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
}

// Every way a request names a model is held at the price of what it
// reaches: Claude Code's [1m] mark and an effort of its own are the model,
// a routing group the dearest of its members, and a model whose price
// isn't known, or a request that names none, the dearest model served,
// never $0.
func TestHoldPriceOfEveryName(t *testing.T) {
	holdHome(t)
	if err := provider.SaveGroup(provider.Group{ID: "mix", Name: "Mix", Members: []string{"cheap/m2", "relay/m1"}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{ID: "low", Name: "Low", Members: []string{"cheap/m2"}}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	const dear, cheap = 1000.0 / 1e6, 1.0 / 1e6
	for _, tc := range []struct {
		model string
		want  float64
	}{
		{"relay/m1", dear},
		{"m1", dear},
		{"m1[1m]", dear},
		{"m1:high", dear},
		{"relay/m1:high", dear},
		{"m2", cheap},
		{"m2[1m]", cheap},
		{"m2:high", cheap}, // not the dearest served
		{"cheap/m2:low", cheap},
		{"group/mix", dear},  // its dearer member
		{"group/low", cheap}, // one member
		{"low", cheap},       // a group by its bare id, not the dearest served
		{"relay/m9", dear},   // no price known: the dearest served
		{"m9", dear},
		{"nobody/serves-this", dear},
		{"", dear},
	} {
		if got := holdPrice(tc.model, 1000, now); math.Abs(got-tc.want) > 1e-12 {
			t.Errorf("holdPrice(%q) = %g a token, want %g", tc.model, got, tc.want)
		}
	}
}

// With no model priced at all, a request held at a price nobody knows is
// held at unknownInputPrice, not $0.
func TestHoldPriceWithNothingPriced(t *testing.T) {
	holdHome(t)
	if err := settings.Save(settings.Settings{}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	for _, model := range []string{"m1", "relay/m1", "", "nobody/serves-this"} {
		if got := holdPrice(model, 1000, now); got != unknownInputPrice/1e6 {
			t.Errorf("holdPrice(%q) with nothing priced = %g a token, want %g", model, got, unknownInputPrice/1e6)
		}
	}
}

// A request whose input is over a price's tier is held at the tier's
// price, as it is billed whole at it.
func TestHoldPriceAtTheTier(t *testing.T) {
	pr := catalog.Price{Input: 2, Tiers: []catalog.Tier{{Above: 200_000, Input: 4}}}
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	if got := inputAt(pr, 100_000, now); got != 2.0/1e6 {
		t.Fatalf("under the tier: %g a token, want 2e-06", got)
	}
	if got := inputAt(pr, 300_000, now); got != 4.0/1e6 {
		t.Fatalf("over the tier: %g a token, want 4e-06", got)
	}
}
