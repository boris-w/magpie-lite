package provider

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
)

// ownsh1p on X: Usage showed gemini-4-argon-trial's tokens and no cost.
// Google gives Gemini 4 Argon to AI Pro trials on eligible devices, the
// same model, so a gemini- id's -trial is priced as its model, at an
// effort after it too. Another vendor's -trial is its own offer and stays
// unpriced.
func TestGeminiTrialIDPricedAsItsModel(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	// models.dev's prices on 2026-11-16
	os.WriteFile(catalog.CachePath(), []byte(`{
	  "google":{"id":"google","models":{
	    "gemini-4-argon":{"id":"gemini-4-argon","cost":{"input":2,"output":10,"cache_read":0.1}},
	    "gemini-4-carbon":{"id":"gemini-4-carbon","cost":{"input":2,"output":10,"cache_read":0.1}}}},
	  "xai":{"id":"xai","models":{
	    "grok-4.7":{"id":"grok-4.7","cost":{"input":3,"output":15}}}},
	  "zhipuai":{"id":"zhipuai","models":{
	    "glm-5.3":{"id":"glm-5.3","cost":{"input":1,"output":4}}}}}`), 0o644)
	catalog.Reset()
	t.Cleanup(catalog.Reset)

	relay := Provider{ID: "relay", Name: "Relay"}
	for id, base := range map[string]string{
		"gemini-4-argon-trial":        "gemini-4-argon",
		"Gemini-4-Argon-Trial":        "gemini-4-argon",
		"google/gemini-4-argon-trial": "gemini-4-argon",
		"gemini-4-carbon-trial":       "gemini-4-carbon",
		"gemini-4-argon-trial-high":   "gemini-4-argon",
		"gemini-4-argon-high-trial":   "gemini-4-argon",
		// kekao on Discord: Antigravity's tiered id, at an effort too
		"gemini-4-argon-tiered":            "gemini-4-argon",
		"gemini-4-argon-tiered-high":       "gemini-4-argon",
		"gemini-4-argon-tiered-extra-high": "gemini-4-argon",
		"google/gemini-4-argon-tiered-low": "gemini-4-argon",
		"gemini-4-argon-trial-extra-high":  "gemini-4-argon",
	} {
		for name, price := range map[string]func(string) (catalog.Price, bool){
			"MakerPrice": MakerPrice, "relay ListPrice": relay.ListPrice} {
			pr, ok := price(id)
			in, out, cr := 2.0, 10.0, 0.1
			if !ok || pr.Input != in || pr.Output != out || pr.CacheRead != cr {
				t.Errorf("%s(%q) = %+v, %v; want %s's $%v/$%v", name, id, pr, ok, base, in, out)
			}
		}
		if got := PricedName(id); got != base && got != "google/"+base { // a route's prefix stays
			t.Errorf("PricedName(%q) = %q, want %q", id, got, base)
		}
	}
	for _, id := range []string{"grok-4.7-trial", "glm-5.3-trial", "gemini-4-argon-trialx", "gemini-4-argon-trial-fast",
		"grok-4.7-tiered", "glm-5.3-tiered-high", "gemini-4-argon-tieredx", "gemini-4-argon-tiered-fast"} {
		if pr, ok := MakerPrice(id); ok {
			t.Errorf("MakerPrice(%q) = %+v; want unpriced", id, pr)
		}
	}
}

// kekao on Discord: gemini-4-hydrogen-tiered-high showed no price. It is
// Antigravity's tiered Gemini 4 Hydrogen at high, priced as the model.
func TestGeminiTieredIDPricedAsItsModel(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	// models.dev's price on 2026-11-25
	os.WriteFile(catalog.CachePath(), []byte(`{
	  "google":{"id":"google","models":{
	    "gemini-4-hydrogen":{"id":"gemini-4-hydrogen","cost":{"input":1.5,"output":7.5,"cache_read":0.075}}}}}`), 0o644)
	catalog.Reset()
	t.Cleanup(catalog.Reset)

	relay := Provider{ID: "relay", Name: "Relay"}
	for _, id := range []string{"gemini-4-hydrogen-tiered-high", "gemini-4-hydrogen-tiered"} {
		for name, price := range map[string]func(string) (catalog.Price, bool){
			"MakerPrice": MakerPrice, "relay ListPrice": relay.ListPrice} {
			if pr, ok := price(id); !ok || pr.Input != 1.5 || pr.Output != 7.5 || pr.CacheRead != 0.075 {
				t.Errorf("%s(%q) = %+v, %v; want $1.5/$7.5", name, id, pr, ok)
			}
		}
		if got := PricedName(id); got != "gemini-4-hydrogen" {
			t.Errorf("PricedName(%q) = %q", id, got)
		}
	}
}
