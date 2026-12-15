package provider

import (
	"testing"
)

// Stop at the caps and Check usage near the cap are kept with the
// provider, off until set, and a save of the rest keeps them.
func TestCapStopAndCarefulKept(t *testing.T) {
	isolate(t)
	if err := Save(Provider{ID: "plan", Name: "Plan", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m"}}); err != nil {
		t.Fatal(err)
	}
	if p, _ := Find("plan"); p.CapStop || p.CapCareful {
		t.Fatalf("on by default: %+v", p)
	}
	if err := SetCapStop("plan", true); err != nil {
		t.Fatal(err)
	}
	if err := SetCapCareful("plan", true); err != nil {
		t.Fatal(err)
	}
	p, _ := Find("plan")
	if !p.CapStop || !p.CapCareful {
		t.Fatalf("not kept: stop %v careful %v", p.CapStop, p.CapCareful)
	}
	p.Name = "Plan 2"
	if err := Save(*p); err != nil {
		t.Fatal(err)
	}
	if p, _ := Find("plan"); !p.CapStop || !p.CapCareful || p.Name != "Plan 2" {
		t.Fatalf("after a save: %+v", p)
	}
	if err := SetCapStop("plan", false); err != nil {
		t.Fatal(err)
	}
	if p, _ := Find("plan"); p.CapStop || !p.CapCareful {
		t.Fatalf("stop off: stop %v careful %v", p.CapStop, p.CapCareful)
	}
}
