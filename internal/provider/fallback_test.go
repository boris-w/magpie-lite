package provider

import (
	"slices"
	"testing"
)

func TestFallbackIsKept(t *testing.T) {
	isolatedKeyHome(t)
	if err := Save(Provider{ID: "plan", Name: "Plan", Key: "k", Chat: "https://plan.example/v1",
		Fallback: []string{" codex/gpt-5.5 ", "", "codex/gpt-5.5", "other/m"}}); err != nil {
		t.Fatal(err)
	}
	p, err := Find("plan")
	if err != nil || !slices.Equal(p.Fallback, []string{"codex/gpt-5.5", "other/m"}) {
		t.Fatalf("custom provider fallback: %v %v", p, err)
	}
}
