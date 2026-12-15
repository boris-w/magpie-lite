package gateway

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// holdPeakClock holds the clock peak hours are read at.
func holdPeakClock(t *testing.T, at time.Time) {
	t.Helper()
	old := peakClock
	peakClock = func() time.Time { return at }
	t.Cleanup(func() { peakClock = old })
}

var utc8 = time.FixedZone("UTC+8", 8*3600)

// kaising00 on X: in a group whose members serve one model, a key on Z.ai's
// GLM Coding Plan, in the plan's peak hours (14:00 to 18:00 UTC+8 on
// weekdays, when a call counts 2x to 3x against the plan), goes behind
// the same model on another plan for as long as the hours last, and is
// back in its place outside them. It passes only those right after it of
// its model on an off-peak plan: never a pay-as-you-go key (money the
// plan's allowance covers), one magpie can't tell, another model, nor one
// used up; a group In turn, by weight or Manual keeps its order.
func TestPlanPeakGoesBehindTheSameModelOnAnotherPlan(t *testing.T) {
	forgetSinks(t)
	s := &Server{}
	glm := func(id string) provider.Member {
		return provider.Member{ID: id + "/glm-5.3", Path: []string{id + "/glm-5.3"}, Model: "glm-5.3",
			Provider: provider.Provider{ID: id, Preset: "zai", Chat: "https://api.z.ai/api/coding/paas/v4", Key: "k-" + id}}
	}
	other := func(id, billing, model string) provider.Member {
		return provider.Member{ID: id + "/" + model, Path: []string{id + "/" + model}, Model: model,
			Provider: provider.Provider{ID: id, Chat: "http://127.0.0.1:1/v1", Key: "k-" + id, Billing: billing}}
	}
	// OpenCode Go, a plan by its preset (no Billing of the user's)
	gop := provider.Member{ID: "go/glm-5.3", Path: []string{"go/glm-5.3"}, Model: "glm-5.3",
		Provider: provider.Provider{ID: "go", Preset: "opencode-go", Chat: "http://127.0.0.1:1/v1", Key: "k-go"}}
	if b := gop.Provider.BillingKind(); b != provider.BillingPlan {
		t.Fatalf("OpenCode Go reads as %q, not a plan", b)
	}
	if b := glm("z").Provider.BillingKind(); b != provider.BillingPlan {
		t.Fatalf("the GLM Coding Plan reads as %q, not a plan", b)
	}
	ids := func(cs []candidate) string {
		var out []string
		for _, c := range cs {
			out = append(out, c.p.ID)
		}
		return strings.Join(out, " ")
	}
	thu := func(h, m int) time.Time { return time.Date(2026, 12, 10, h, m, 0, 0, utc8) }
	peak, peakEnd := thu(15, 0), thu(18, 0)
	for _, c := range []struct {
		name    string
		at      time.Time
		routing string
		ms      []provider.Member
		want    string
		peaked  []string // the ones the trace says went behind for peak hours
	}{
		{"in peak hours", peak, provider.Ordered, []provider.Member{glm("z"), gop}, "go z", []string{"z"}},
		{"in peak hours, Smart", peak, "", []provider.Member{glm("z"), gop}, "go z", []string{"z"}},
		{"in peak hours, a plan the user says", peak, provider.Ordered, []provider.Member{glm("z"), other("p", provider.BillingPlan, "glm-5.3")}, "p z", []string{"z"}},
		{"at 13:59", thu(13, 59), provider.Ordered, []provider.Member{glm("z"), gop}, "z go", nil},
		{"at 18:00", peakEnd, provider.Ordered, []provider.Member{glm("z"), gop}, "z go", nil},
		{"on Saturday", time.Date(2026, 12, 12, 15, 0, 0, 0, utc8), provider.Ordered, []provider.Member{glm("z"), gop}, "z go", nil},
		{"the same instant in UTC", peak.UTC(), provider.Ordered, []provider.Member{glm("z"), gop}, "go z", []string{"z"}},
		{"already behind", peak, provider.Ordered, []provider.Member{gop, glm("z")}, "go z", nil},
		{"behind pay as you go: stays", peak, provider.Ordered, []provider.Member{glm("z"), other("d", provider.BillingPAYG, "glm-5.3")}, "z d", nil},
		{"behind one magpie can't tell: stays", peak, provider.Ordered, []provider.Member{glm("z"), other("u", "", "glm-5.3")}, "z u", nil},
		{"behind another model: stays", peak, provider.Ordered, []provider.Member{glm("z"), other("k", provider.BillingPlan, "kimi-k3")}, "z k", nil},
		{"never past pay as you go to a plan after it", peak, provider.Ordered, []provider.Member{glm("z"), other("d", provider.BillingPAYG, "glm-5.3"), gop}, "z d go", nil},
		{"never past another model", peak, provider.Ordered, []provider.Member{glm("z"), other("k", provider.BillingPlan, "kimi-k3"), gop}, "z k go", nil},
		{"behind the last plan of the run, the rest in place", peak, provider.Ordered,
			[]provider.Member{glm("z"), gop, other("p", provider.BillingPlan, "glm-5.3"), other("d", provider.BillingPAYG, "glm-5.3")}, "go p z d", []string{"z"}},
		{"two in peak hours keep their order", peak, provider.Ordered, []provider.Member{glm("z"), glm("y"), gop}, "go z y", []string{"z", "y"}},
		{"both in peak hours: stays", peak, provider.Ordered, []provider.Member{glm("z"), glm("y")}, "z y", nil},
		{"In turn", peak, provider.Rotate, []provider.Member{glm("z"), gop}, "", nil},
		{"by weight", peak, provider.Weighted, []provider.Member{glm("z"), gop}, "", nil},
		{"Manual", peak, provider.Manual, []provider.Member{glm("z"), gop}, "z go", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			holdPeakClock(t, c.at)
			g := provider.Group{ID: "g", Routing: c.routing}
			out, pl := s.planGroup(g, c.ms, provider.Chat)
			if c.want == "" {
				// a routing that goes round: whatever it puts first,
				// nothing says it went behind for peak hours
				for _, w := range pl.order {
					if w.PlanPeak != nil {
						t.Fatalf("%s: %s went behind for peak hours", c.routing, w.Provider)
					}
				}
				return
			}
			if got := ids(out); got != c.want {
				t.Fatalf("order %q, want %q", got, c.want)
			}
			var peaked []string
			for i, w := range pl.order {
				if w.Provider != out[i].p.ID {
					t.Fatalf("trace %d is %s, the plan's %s", i, w.Provider, out[i].p.ID)
				}
				if w.PlanPeak != nil {
					peaked = append(peaked, w.Provider)
					if !w.PlanPeak.Equal(peakEnd) {
						t.Fatalf("%s: peak hours till %v, want %v", w.Provider, w.PlanPeak, peakEnd)
					}
				}
			}
			if !slices.Equal(peaked, c.peaked) {
				t.Fatalf("trace says %v went behind for peak hours, want %v", peaked, c.peaked)
			}
			// the preview (PlanGroup) plans the same
			if dry, _ := planGroupAs(g, c.ms, provider.Chat, true); ids(dry) != c.want {
				t.Fatalf("preview order %q, want %q", ids(dry), c.want)
			}
		})
	}
}

// A group in the group is one place: a GLM plan of the outer group in its
// peak hours goes behind the whole of a group of the same model on
// another plan, and one inside goes behind only within it, by its own
// routing.
func TestPlanPeakInAGroupInTheGroup(t *testing.T) {
	forgetSinks(t)
	holdPeakClock(t, time.Date(2026, 12, 10, 15, 0, 0, 0, utc8))
	s := &Server{}
	mem := func(id string, p provider.Provider, via ...provider.Group) provider.Member {
		path := []string{}
		for _, g := range via {
			path = append(path, provider.GroupPrefix+g.ID)
		}
		path = append(path, id+"/glm-5.3")
		p.ID = id
		return provider.Member{ID: path[0], Path: path, Via: via, Provider: p, Model: "glm-5.3"}
	}
	zai := provider.Provider{Preset: "zai", Chat: "https://api.z.ai/api/coding/paas/v4", Key: "k"}
	plan := provider.Provider{Chat: "http://127.0.0.1:1/v1", Key: "k", Billing: provider.BillingPlan}
	ids := func(cs []candidate) string {
		var out []string
		for _, c := range cs {
			out = append(out, c.p.ID)
		}
		return strings.Join(out, " ")
	}
	inner := provider.Group{ID: "inner", Routing: provider.Ordered}
	outer := provider.Group{ID: "outer", Routing: provider.Ordered}
	// the outer group's GLM plan, then a group of two plans
	out, _ := s.planGroup(outer, []provider.Member{mem("z", zai), mem("a", plan, inner), mem("b", plan, inner)}, provider.Chat)
	if got := ids(out); got != "a b z" {
		t.Fatalf("outer's GLM plan: order %q, want behind the whole inner group", got)
	}
	// an inner group of a plan and a pay-as-you-go key is one place: the
	// GLM plan doesn't go into the middle of it, nor past it
	payg := provider.Provider{Chat: "http://127.0.0.1:1/v1", Key: "k", Billing: provider.BillingPAYG}
	out, _ = s.planGroup(outer, []provider.Member{mem("z", zai), mem("a", plan, inner), mem("p", payg, inner)}, provider.Chat)
	if got := ids(out); got != "z a p" {
		t.Fatalf("outer's GLM plan before a group with pay as you go: order %q, want it kept ahead", got)
	}
	// a GLM plan in the inner group, a plan after it there, a plan in
	// outer after the inner group: it goes behind the inner one only
	out, pl := s.planGroup(outer, []provider.Member{mem("z", zai, inner), mem("a", plan, inner), mem("c", plan)}, provider.Chat)
	if got := ids(out); got != "a z c" {
		t.Fatalf("inner's GLM plan: order %q, want [a z c]", got)
	}
	if pl.order[1].PlanPeak == nil {
		t.Fatalf("trace %+v: inner's GLM plan not told", pl.order)
	}
	// the inner group In turn keeps its own order, whatever outer's
	inner.Routing = provider.Rotate
	out, pl = s.planGroup(outer, []provider.Member{mem("z", zai, inner), mem("a", plan, inner), mem("c", plan)}, provider.Chat)
	for _, w := range pl.order {
		if w.PlanPeak != nil {
			t.Fatalf("an inner group In turn: %s went behind for peak hours (%s)", w.Provider, ids(out))
		}
	}
}
