package gateway

import (
	"testing"

	"github.com/yetone/magpie/internal/usage"
)

// fastRec is an answered call of acct on model, written at about tps
// tokens a second.
func fastRec(acct, model string, tps int, served string) usage.Record {
	const out = 300
	return usage.Record{Provider: "codex", ProviderAccount: acct, Model: model, Served: served, Status: 200,
		Output: out, TTFT: 500, FirstReasoning: 500, FirstText: 600, Millis: 500 + int64(out*1000/tps), Reasoning: 12}
}

// The account rows' word is read from the calls already made: an
// account most of whose latest calls the backend moved to another model
// is "moved"; one that writes far slower than the provider's other
// accounts on the same model is "slower", once each side has enough
// calls; too few calls say nothing.
func TestServedStatsVerdicts(t *testing.T) {
	var recs []usage.Record
	for i := range 12 {
		recs = append(recs, fastRec("a@example.com", "gpt-5.5", 60, ""))
		recs = append(recs, fastRec("b@example.com", "gpt-5.5", 62, ""))
		recs = append(recs, fastRec("slow@example.com", "gpt-5.5", 20, ""))
		if i < 3 {
			recs = append(recs, fastRec("few@example.com", "gpt-5.5", 20, ""))
		}
	}
	for i := range 4 {
		served := "gpt-5.5"
		if i > 0 {
			served = "gpt-5.2"
		}
		recs = append(recs, fastRec("moved@example.com", "gpt-5.5", 60, served))
	}
	recs = append(recs, fastRec("a@example.com", "gpt-5.4", 90, ""))
	got := map[string]ServedAccount{}
	res := servedStatsOf("codex", recs)
	for _, a := range res.Accounts {
		got[a.Account+" "+a.Model] = a
	}
	for who, want := range map[string]string{
		"a@example.com gpt-5.5":     "",
		"b@example.com gpt-5.5":     "",
		"slow@example.com gpt-5.5":  "slower",
		"few@example.com gpt-5.5":   "",
		"moved@example.com gpt-5.5": "moved",
		"a@example.com gpt-5.4":     "",
	} {
		a, ok := got[who]
		if !ok || a.Verdict != want {
			t.Errorf("%s: %+v, want %q", who, a, want)
		}
	}
	if m := got["moved@example.com gpt-5.5"]; m.Moved != 3 || m.Served != "gpt-5.2" || m.Latest != 4 {
		t.Errorf("moved: %+v", m)
	}
	if s := got["slow@example.com gpt-5.5"]; s.TPS > 25 || s.Others < 50 || s.SpeedN != 12 || s.OthersN < 24 {
		t.Errorf("slow: %+v", s)
	}
	if len(res.Models) != 2 || res.Models[0] != "gpt-5.5" {
		t.Errorf("models %v", res.Models)
	}
	// one moved call of many is told in the numbers, not as a verdict
	one := []usage.Record{fastRec("x@example.com", "gpt-5.5", 60, "gpt-5.2")}
	for range 9 {
		one = append(one, fastRec("x@example.com", "gpt-5.5", 60, ""))
	}
	if a := servedStatsOf("codex", one).Accounts[0]; a.Verdict != "" || a.Moved != 1 {
		t.Errorf("one moved of ten: %+v", a)
	}
}

// A check's speeds are set beside each other: one far from the others'
// median is unlike them, and with fewer than three none is.
func TestServedCheckUnlikeOthers(t *testing.T) {
	ps := []ServedProbe{{TPS: 60}, {TPS: 58}, {TPS: 20}, {TPS: 120}, {}}
	unlikeOthers(ps)
	if ps[0].Unlike != "" || ps[1].Unlike != "" || ps[2].Unlike != "slower" || ps[3].Unlike != "faster" || ps[4].Unlike != "" {
		t.Fatalf("%+v", ps)
	}
	two := []ServedProbe{{TPS: 60}, {TPS: 20}}
	unlikeOthers(two)
	if two[0].Unlike != "" || two[1].Unlike != "" {
		t.Fatalf("two: %+v", two)
	}
}
