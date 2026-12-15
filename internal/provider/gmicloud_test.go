package provider

import "testing"

// The site's builder hands the preset, key and model IDs to the same
// parser the app uses before its import preview.
func TestGMICloudImportLink(t *testing.T) {
	p, err := ParseImport("magpie://import?preset=gmicloud&key=gmi-fixture-key&models=deepseek-ai/DeepSeek-V3,moonshotai/Kimi-K2")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "gmicloud" || p.Preset != "gmicloud" || p.Name != "GMI Cloud" || p.Icon != "gmicloud" || p.Chat != "https://api.gmi-serving.com/v1" || p.Key != "gmi-fixture-key" {
		t.Fatalf("imported: %+v", p)
	}
	if len(p.Models) != 2 || p.Models[0] != "deepseek-ai/DeepSeek-V3" || p.Models[1] != "moonshotai/Kimi-K2" {
		t.Fatalf("models: %q", p.Models)
	}
}
