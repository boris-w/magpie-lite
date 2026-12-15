package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/settings"
)

// useDeepSeekCatalog puts a catalog in the cache that lists DeepSeek's
// deepseek-flash at its off-peak price, as models.dev's api.json does
// (its peak multiplier left out), OpenCode Zen's deepseek-v4.1-flash at
// its flat price and an OpenAI model: no network.
func useDeepSeekCatalog(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	model := func(id string, in, out float64) map[string]any {
		return map[string]any{"id": id, "cost": map[string]any{"input": in, "output": out}}
	}
	b, _ := json.Marshal(map[string]any{
		"deepseek": map[string]any{"id": "deepseek", "models": map[string]any{
			"deepseek-flash": model("deepseek-flash", 0.15, 0.6), "deepseek-v4.1-flash": model("deepseek-v4.1-flash", 0.15, 0.6)}},
		"opencode": map[string]any{"id": "opencode", "models": map[string]any{
			"deepseek-v4.1-flash": model("deepseek-v4.1-flash", 0.3, 1.2)}},
		"openai": map[string]any{"id": "openai", "models": map[string]any{
			"gpt-6-astra": model("gpt-6-astra", 2, 8)}},
	})
	if err := os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(catalog.CachePath(), b, 0o600); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	t.Cleanup(catalog.Reset)
}

// A DeepSeek model's list price doubles at DeepSeek's peak hours, at the
// provider's price rate still, and so does a price the user set for it:
// the vendor doubles whatever its off-peak price is. OpenCode Zen's flat
// price and another vendor's model hold at every hour, set or not.
func TestPriceOfPeak(t *testing.T) {
	useDeepSeekCatalog(t)
	peak := time.Date(2026, 10, 29, 2, 0, 0, 0, time.UTC) // a Thursday
	off := time.Date(2026, 10, 29, 11, 0, 0, 0, time.UTC)
	preset := func(id string) Provider {
		p, err := FromPreset(id)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	at := func(s settings.Settings, p Provider, model string, tm time.Time) float64 {
		t.Helper()
		pr, ok := priceOf(s, p, true, model, time.Time{})
		if !ok {
			t.Fatalf("%s %s: unpriced", p.ID, model)
		}
		return pr.In(tm).Input
	}
	none := settings.Settings{}
	ds := preset("deepseek")
	if a, b := at(none, ds, "deepseek-flash", peak), at(none, ds, "deepseek-flash", off); a != 0.3 || b != 0.15 {
		t.Errorf("deepseek-flash: %v at peak, %v off-peak; want 0.3, 0.15", a, b)
	}
	half := ds
	half.PriceRate = 0.5
	if a := at(none, half, "deepseek-flash", peak); a != 0.15 {
		t.Errorf("deepseek-flash at a 0.5 rate: %v at peak, want 0.15", a)
	}
	cc := preset("commandcode") // no catalog of its own: DeepSeek's price
	if a, b := at(none, cc, "deepseek/deepseek-v4.1-flash", peak), at(none, cc, "deepseek/deepseek-v4.1-flash", off); a != 0.3 || b != 0.15 {
		t.Errorf("commandcode deepseek-v4.1-flash: %v at peak, %v off-peak", a, b)
	}
	zen := preset("opencode-zen")
	if a, b := at(none, zen, "deepseek-v4.1-flash", peak), at(none, zen, "deepseek-v4.1-flash", off); a != 0.3 || b != 0.3 {
		t.Errorf("opencode zen deepseek-v4.1-flash: %v at peak, %v off-peak; want 0.3 both", a, b)
	}
	oa := preset("openai")
	if a, b := at(none, oa, "gpt-6-astra", peak), at(none, oa, "gpt-6-astra", off); a != 2 || b != 2 {
		t.Errorf("gpt-6-astra: %v at peak, %v off-peak; want 2 both", a, b)
	}
	// the user's own price for the model, or for every model of DeepSeek
	in, out, cache := 0.2, 0.8, 0.02
	for _, key := range []string{"deepseek/deepseek-flash", "deepseek/*", AnyPriceKey("deepseek-flash")} {
		s := settings.Settings{ModelPrices: map[string]settings.ModelPrice{key: {Input: &in, Output: &out, CacheRead: &cache, CacheWrite: &cache}}}
		if a, b := at(s, ds, "deepseek-flash", peak), at(s, ds, "deepseek-flash", off); a != 0.4 || b != 0.2 {
			t.Errorf("set at %s: %v at peak, %v off-peak; want 0.4, 0.2", key, a, b)
		}
	}
	for _, c := range []struct {
		p     Provider
		model string
	}{{zen, "deepseek-v4.1-flash"}, {oa, "gpt-6-astra"}} {
		for _, key := range []string{c.p.ID + "/" + c.model, AnyPriceKey(c.model)} {
			s := settings.Settings{ModelPrices: map[string]settings.ModelPrice{key: {Input: &in, Output: &out, CacheRead: &cache, CacheWrite: &cache}}}
			if a, b := at(s, c.p, c.model, peak), at(s, c.p, c.model, off); a != 0.2 || b != 0.2 {
				t.Errorf("%s set at %s: %v at peak, %v off-peak; want 0.2 both", c.p.ID, key, a, b)
			}
		}
	}
	// a provider gone since, priced at its maker's
	if pr, ok := priceOf(none, Provider{ID: "deepseek"}, false, "deepseek-flash", time.Time{}); !ok || pr.In(peak).Input != 0.3 {
		t.Errorf("removed deepseek: %+v %v", pr, ok)
	}
}

// ollamaCloudCatalog is models.dev's api.json as magpie had it on
// 2026-11-01, these entries byte for byte (descriptions and the like left
// out): Ollama Cloud's DeepSeek models at their Off-Peak row of
// https://ollama.com/pricing, its GLM at its one price, and DeepSeek's own
// API beside it.
const ollamaCloudCatalog = `{
"ollama-cloud":{"id":"ollama-cloud","api":"https://ollama.com/v1","name":"Ollama Cloud","models":{
"deepseek-v4.1-flash":{"id":"deepseek-v4.1-flash","cost":{"input":0.15,"output":0.6,"cache_read":0.003}},
"deepseek-v4.1-flash:1017":{"id":"deepseek-v4.1-flash:1017","cost":{"input":0.15,"output":0.6,"cache_read":0.003}},
"deepseek-v4-pro":{"id":"deepseek-v4-pro","cost":{"input":0.66,"output":1.98,"cache_read":0.022}},
"glm-5.3":{"id":"glm-5.3","cost":{"input":1.4,"output":4.4,"cache_read":0.26}}}},
"deepseek":{"id":"deepseek","api":"https://api.deepseek.com","name":"DeepSeek","models":{
"deepseek-v4-pro":{"id":"deepseek-v4-pro","cost":{"input":0.66,"output":1.98,"cache_read":0.013}}}}
}`

// Ollama Cloud's DeepSeek V4.1 Flash and V4 Pro cost their listed
// (off-peak) price outside 12:00 to 18:00 UTC on weekdays and all of
// Saturday and Sunday, and double in those hours, which is its pricing page's peak
// row ($0.30/$1.20, $1.32/$3.96). Every edge is checked a minute either
// side, on the clock of the far zones a call can be written in. Its GLM,
// and DeepSeek's own API in Ollama's peak hours, cost what they did.
func TestOllamaCloudOffPeakPrice(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	if err := os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(catalog.CachePath(), []byte(ollamaCloudCatalog), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	oc, err := FromPreset("ollama-cloud")
	if err != nil {
		t.Fatal(err)
	}
	ds, err := FromPreset("deepseek")
	if err != nil {
		t.Fatal(err)
	}
	none := settings.Settings{}
	price := func(p Provider, model string, tm time.Time) catalog.Price {
		t.Helper()
		pr, ok := p.PriceAt(none, model, tm)
		if !ok {
			t.Fatalf("%s %s: unpriced", p.ID, model)
		}
		return pr.In(tm)
	}
	zones := []*time.Location{time.UTC, time.FixedZone("+14", 14*3600), time.FixedZone("-11", -11*3600)}
	utc := func(day, hm string) time.Time {
		v, err := time.Parse("2006-01-02 15:04", day+" "+hm)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		day, hm string
		peak    bool
	}{
		{"2026-10-28", "11:59", false}, // a Wednesday
		{"2026-10-28", "12:00", true},
		{"2026-10-28", "17:59", true},
		{"2026-10-28", "18:00", false},
		{"2026-10-28", "02:00", false}, // DeepSeek's peak, not Ollama's
		{"2026-10-26", "12:00", true},  // a Monday
		{"2026-10-30", "17:59", true},  // a Friday
		{"2026-10-05", "13:00", true},  // a Chinese holiday: Ollama names none
		{"2026-10-31", "12:00", false}, // a Saturday
		{"2026-11-01", "17:59", false}, // a Sunday
	} {
		for _, z := range zones {
			tm := utc(c.day, c.hm).In(z)
			name := c.day + " " + c.hm + " UTC in " + z.String()
			f, pro := price(oc, "deepseek-v4.1-flash", tm), price(oc, "deepseek-v4-pro", tm)
			dated := price(oc, "deepseek-v4.1-flash:1017", tm)
			wantF := catalog.Price{Input: 0.15, Output: 0.6, CacheRead: 0.003}
			wantP := catalog.Price{Input: 0.66, Output: 1.98, CacheRead: 0.022}
			if c.peak {
				wantF, wantP = wantF.Times(2), wantP.Times(2)
			}
			if !f.Same(wantF) || !dated.Same(wantF) {
				t.Errorf("%s: flash %+v, dated %+v, want %+v", name, f, dated, wantF)
			}
			if !pro.Same(wantP) {
				t.Errorf("%s: pro %+v, want %+v", name, pro, wantP)
			}
			if g := price(oc, "glm-5.3", tm); !g.Same(catalog.Price{Input: 1.4, Output: 4.4, CacheRead: 0.26}) {
				t.Errorf("%s: glm-5.3 %+v, want its one price", name, g)
			}
			// DeepSeek's own API keeps its own hours: off-peak at Ollama's
			// peak, at peak at 02:00 on a weekday that isn't a holiday
			dsWant := catalog.Price{Input: 0.66, Output: 1.98, CacheRead: 0.013}
			if catalog.PeakDeepSeek.At(tm) {
				dsWant = dsWant.Times(2)
			}
			if d := price(ds, "deepseek-v4-pro", tm); !d.Same(dsWant) {
				t.Errorf("%s: deepseek's own %+v, want %+v", name, d, dsWant)
			}
		}
	}
	// the page's peak row, to the cent
	peak := price(oc, "deepseek-v4-pro", utc("2026-10-28", "15:00"))
	if peak.Input != 1.32 || peak.Output != 3.96 || peak.CacheRead != 0.044 {
		t.Errorf("deepseek-v4-pro at peak: %+v, want $1.32/$3.96/$0.044", peak)
	}
}

// A removed relay still uses its own pricing hours across client time zones.
func TestUnknownProviderAtMakersPeak(t *testing.T) {
	useDeepSeekCatalog(t)
	none := settings.Settings{}
	zones := []*time.Location{time.UTC, time.FixedZone("+14", 14*3600), time.FixedZone("-11", -11*3600)}
	for _, c := range []struct {
		at   time.Time
		peak bool
	}{
		{time.Date(2026, 11, 26, 2, 0, 0, 0, time.UTC), true},    // a Thursday, 10:00 in China
		{time.Date(2026, 11, 26, 9, 59, 0, 0, time.UTC), true},   // its last minute
		{time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC), false},  // its end
		{time.Date(2026, 11, 26, 4, 30, 0, 0, time.UTC), false},  // between the two
		{time.Date(2026, 11, 28, 2, 0, 0, 0, time.UTC), false},   // a Saturday
		{time.Date(2026, 10, 5, 2, 0, 0, 0, time.UTC), false},    // 国庆节
		{time.Date(2026, 11, 25, 16, 30, 0, 0, time.UTC), false}, // the old 2025 night window
	} {
		for _, id := range []string{"a-relay-removed-since", "workbuddy"} {
			for _, model := range []string{"deepseek-flash", "deepseek-v4.1-flash", "deepseek/deepseek-v4.1-flash"} {
				pr, ok := priceOf(none, Provider{ID: id}, false, model, time.Time{})
				if !ok {
					t.Fatalf("%s %s: unpriced", id, model)
				}
				want := 0.15
				for _, z := range zones {
					if got := pr.In(c.at.In(z)).Input; got != want {
						t.Errorf("%s %s at %v: %v, want %v", id, model, c.at.In(z), got, want)
					}
				}
			}
			pr, ok := priceOf(none, Provider{ID: id}, false, "gpt-6-astra", time.Time{})
			if !ok || pr.Peak != "" || pr.In(c.at).Input != 2 {
				t.Errorf("%s gpt-6-astra at %v: %+v %v, want 2 at every hour", id, c.at, pr, ok)
			}
		}
	}
}
