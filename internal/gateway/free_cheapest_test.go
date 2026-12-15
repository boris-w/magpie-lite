package gateway

import (
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// Free, then cheapest is a group's: a provider saved with it keeps Smart,
// and a group keeps it.
func TestFreeCheapestIsAGroupsOnly(t *testing.T) {
	fresh(t)
	if err := provider.Save(provider.Provider{ID: "rl", Name: "Relay", Key: "k", Chat: "https://relay.example/v1", Models: []string{"m"}, Routing: provider.FreeCheapest}); err != nil {
		t.Fatal(err)
	}
	if p, err := provider.Find("rl"); err != nil || p.Routing != "" {
		t.Fatalf("a provider kept routing free-cheap, want Smart: %v %+v", err, p)
	}
	if err := provider.SaveGroup(provider.Group{ID: "c", Name: "C", Members: []string{"rl/m"}, Routing: provider.FreeCheapest}); err != nil {
		t.Fatal(err)
	}
	if gs := provider.Groups(); len(gs) != 1 || gs[0].Routing != provider.FreeCheapest {
		t.Fatalf("the group didn't keep Free, then cheapest: %+v", gs)
	}
}
