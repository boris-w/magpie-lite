package gui

import (
	"os"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// An agent on a routing group whose ref carries Claude Code's [1m] mark is
// on that group: the gateway asks GroupFor, which takes the mark off, and
// the Providers page asks GroupFinder, which did not — so the page listed
// the agent on none of the group's providers while every request it made
// went through them.
func TestGroupFinderTakesTheOneMMark(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p := provider.Provider{ID: "relay", Name: "Relay", Chat: "http://127.0.0.1:1/v1", Key: "key",
		Models: []string{"m1"}}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{ID: "m1", Name: "M1", Members: []string{"relay/m1"}}); err != nil {
		t.Fatal(err)
	}

	find := provider.GroupFinder()
	for _, ref := range []string{"group/m1", "group/m1[1m]"} {
		g, members, ok := find(ref)
		if !ok {
			t.Errorf("%s: the group is not found, though the gateway routes it", ref)
			continue
		}
		if g.ID != "m1" {
			t.Errorf("%s: found %q", ref, g.ID)
		}
		if len(members) != 1 || members[0].Provider.ID != "relay" || members[0].Model != "m1" {
			t.Errorf("%s: members %+v", ref, members)
		}
	}
	// the gateway's own way of asking, for the same ref: it takes the mark
	// off already, which is the difference this page was on the wrong side of
	if id, ok := provider.GroupFor("m1[1m]"); !ok || id != "group/m1" {
		t.Errorf("GroupFor: %q %v", id, ok)
	}
}
