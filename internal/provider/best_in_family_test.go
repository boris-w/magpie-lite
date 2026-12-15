package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
)

// #9871: OpenCode Go lists its newest GLM and MiniMax last, past the 24
// served. Best in family serves them in their family's place, and the
// editor marks best exactly what is served, so no model it draws solid is
// left out.
func TestBestInFamilyListedLast(t *testing.T) {
	autolistHome(t)
	modelsDevZenFree(t)
	body, err := os.ReadFile(filepath.Join("testdata", "opencode-go-models-2026-12-12.json"))
	if err != nil {
		t.Fatal(err)
	}
	var list struct{ Data []struct{ ID string } }
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}
	var live []catalog.Model
	for _, m := range list.Data {
		live = append(live, catalog.Model{ID: m.ID})
	}
	if err := catalog.SaveLive("go", OpenCodeGoChat, live); err != nil {
		t.Fatal(err)
	}
	p := Provider{ID: "go", Name: "OpenCode Go", Preset: "opencode-go", Catalog: "opencode-go", Key: "sk-go",
		Chat: OpenCodeGoChat, Responses: OpenCodeGoChat, Anthropic: OpenCodeGoAnthropic, BestInFamily: true}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	q, err := Find("go")
	if err != nil {
		t.Fatal(err)
	}
	ids := func(ms []catalog.Model) (out []string) {
		for _, m := range ms {
			out = append(out, m.ID)
		}
		return out
	}
	exposed := ids(q.Exposed())
	for _, id := range []string{"glm-5.4", "minimax-m4", "deepseek-v4-pro", "kimi-k3.1-pro"} {
		if !slices.Contains(exposed, id) {
			t.Errorf("%s not served: %v", id, exposed)
		}
	}
	for _, id := range []string{"glm-5.3", "minimax-m3"} {
		if slices.Contains(exposed, id) {
			t.Errorf("older %s served: %v", id, exposed)
		}
	}
	if len(exposed) > manyModels {
		t.Errorf("%d served, over %d", len(exposed), manyModels)
	}
	if newest := ids(q.NewestInFamily(q.Available())); !slices.Equal(newest, exposed) {
		t.Errorf("the editor marks %v, served %v", newest, exposed)
	}
}
