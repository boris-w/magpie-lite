package gateway

import (
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// The time a group's routing last changed is kept across saves that
// leave it, and set by one that changes it.
func TestGroupRoutedAtFollowsTheRouting(t *testing.T) {
	fresh(t)
	if err := provider.Save(provider.Provider{ID: "pa", Name: "PA", Key: "a", Models: []string{"m1"}, Anthropic: "http://127.0.0.1:1/v1"}); err != nil {
		t.Fatal(err)
	}
	g := provider.Group{ID: "rt", Name: "RT", Members: []string{"pa/m1"}}
	if err := provider.SaveGroup(g); err != nil {
		t.Fatal(err)
	}
	if at := provider.GroupRoutedAt("rt"); !at.IsZero() {
		t.Fatalf("a new group's routing changed at %v", at)
	}
	g.Routing = provider.Pace
	if err := provider.SaveGroup(g); err != nil {
		t.Fatal(err)
	}
	at := provider.GroupRoutedAt("rt")
	if at.IsZero() {
		t.Fatal("a routing change isn't kept")
	}
	g.Note = "work"
	if err := provider.SaveGroup(g); err != nil {
		t.Fatal(err)
	}
	if again := provider.GroupRoutedAt("rt"); !again.Equal(at) {
		t.Fatalf("a note's save moved it from %v to %v", at, again)
	}
}
