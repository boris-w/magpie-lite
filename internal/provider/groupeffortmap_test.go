package provider

import (
	"slices"
	"testing"
)

// The levels a group lists take, for a member with a map, the levels the
// map is asked for besides its model's own.
func TestGroupLevelsWithEffortMap(t *testing.T) {
	effortHome(t)
	if err := SetModelEfforts("a/m", []string{"low", "medium", "high"}); err != nil {
		t.Fatal(err)
	}
	if err := SetModelEfforts("a/n", []string{"medium", "high", "xhigh", "max"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveGroup(Group{Name: "Mapped", Members: []string{"a/m", "a/n"}, EffortMaps: map[string]map[string]string{"a/m": {"xhigh": "high", "max": "high"}}}); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(Catalog(), func(e Entry) bool { return e.ID == GroupPrefix+"mapped" })
	if i < 0 {
		t.Fatal("not listed")
	}
	if got := Catalog()[i].Efforts; !slices.Equal(got, []string{"medium", "high", "xhigh", "max"}) {
		t.Fatalf("levels %v", got)
	}
}
