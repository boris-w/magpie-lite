package provider

import (
	"context"
	"testing"
)

// The decision model on the Qwen AI platform's pay as you go (#1506), at
// maas.qianwenaiapi.com as decision-model-preview's page gives it, apart
// from Bailian's, which shows Bailian's icon.
func TestQwenDecisionPreset(t *testing.T) {
	p, err := FromPreset("qwen-decision")
	if err != nil {
		t.Fatal(err)
	}
	if !p.DecideOnly() || p.Jev() != BailianDecision || p.DecideVia() != ViaSystemOne {
		t.Fatalf("preset: %+v", p)
	}
	if u, err := p.DecideModelURL(context.Background(), BailianDecision); err != nil || u != "https://maas.qianwenaiapi.com/compatible-mode/v1/systemone" {
		t.Fatalf("asked at %q %v", u, err)
	}
	if Preset("qwen-decision").Icon != "qwen-color" || Preset("bailian-decision").Icon != "bailian-color" {
		t.Fatal("icons")
	}
}
