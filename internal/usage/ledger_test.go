package usage

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// The ledger lists a period's calls newest first, each with the model
// asked for, sent and served, marked when another answered, and its cost
// at list price; it filters by agent, failure and text; a record written
// before the requested and served models were kept still loads; the CSV
// has one row a call.
func TestLedger(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	// a maker's API list price for sol: $2 in, $8 out, $0.5 a
	// cached read, $2.5 a cache write, per million
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	os.WriteFile(catalog.CachePath(), []byte(`{"anthropic":{"id":"anthropic","models":{"sol":{"id":"sol","cost":{"input":2,"output":8,"cache_read":0.5,"cache_write":2.5}}}}}`), 0o644)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "https://relay.example/v1", Catalog: "vendor"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := `{"t":"` + now.Add(-3*time.Hour).Format(time.RFC3339Nano) + `","agent":"claude","provider":"relay","host":"relay.example","model":"sol","in":1000,"out":100,"ms":900,"status":200}`
	os.MkdirAll(filepath.Dir(Path()), 0o755)
	if err := os.WriteFile(Path(), []byte(old+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	Append(Record{Time: now.Add(-2 * time.Hour), Agent: "codex", Provider: "relay", Host: "relay.example", Model: "sol", Requested: "fast", Served: "luna",
		Input: 2000, Output: 500, CacheRead: 4000, CacheWrite: 1000, Effort: "high", Millis: 3200, TTFT: 400, Status: 200, Session: "s1", RouteID: 123})
	Append(Record{Time: now.Add(-1 * time.Hour), Agent: "codex", Provider: "relay", Host: "relay.example", Model: "sol", Requested: "relay/sol", Served: "sol-2026-01-01",
		Input: 10, Output: 1, Millis: 100, Status: 200})
	Append(Record{Time: now.Add(-30 * time.Minute), Agent: "codex", Provider: "relay", Host: "relay.example", Model: "sol", Requested: "fast", Millis: 50, Status: 429})
	Append(Record{Time: now.Add(-40 * 24 * time.Hour), Agent: "codex", Provider: "relay", Model: "sol", Input: 1}) // before the month

	rows, sum, agents := Ledger(Month, Filter{})
	if len(rows) != 4 || sum.Calls != 4 || sum.Errors != 1 || strings.Join(agents, ",") != "claude,codex" {
		t.Fatalf("rows %d, %+v, agents %v", len(rows), sum, agents)
	}
	if rows[0].Status != 429 || rows[3].Agent != "claude" {
		t.Fatalf("not newest first: %+v", rows)
	}
	sw := rows[2]
	if sw.RouteID != 123 || sw.Requested != "fast" || sw.Model != "sol" || sw.Served != "luna" || !sw.Swapped || !sw.Priced {
		t.Fatalf("swapped row %+v", sw)
	}
	if want := (2000*2 + 500*8 + 4000*0.5 + 1000*2.5) / 1e6; sw.Cost != want {
		t.Fatalf("cost %v, want %v", sw.Cost, want)
	}
	if rows[1].Swapped || rows[1].Served != "sol-2026-01-01" {
		t.Fatalf("a dated name is the same model: %+v", rows[1])
	}
	if rows[3].RouteID != 0 || rows[3].Requested != "" || rows[3].Served != "" || rows[3].Input != 1000 || !rows[3].Priced {
		t.Fatalf("old record %+v", rows[3])
	}
	if rows[0].Priced || rows[0].Cost != 0 {
		t.Fatalf("a call with no tokens has no cost: %+v", rows[0])
	}

	if rows, _, _ := Ledger(Month, Filter{Agent: "claude"}); len(rows) != 1 || rows[0].Agent != "claude" {
		t.Fatalf("agent filter: %+v", rows)
	}
	if rows, s, _ := Ledger(Month, Filter{Failed: true}); len(rows) != 1 || rows[0].Status != 429 || s.Calls != 1 {
		t.Fatalf("failed filter: %+v", rows)
	}
	if rows, _, _ := Ledger(Month, Filter{Query: "LUNA"}); len(rows) != 1 || rows[0].Served != "luna" {
		t.Fatalf("query filter: %+v", rows)
	}
	if rows, _, _ := Ledger(All, Filter{}); len(rows) != 5 {
		t.Fatalf("all: %d", len(rows))
	}

	var b strings.Builder
	if err := WriteCSV(&b, rows[1:3]); err != nil {
		t.Fatal(err)
	}
	want := strings.Join(CSVHeader, ",") + "\n" +
		rows[1].Time.Format(time.RFC3339) + ",codex,relay/sol,relay,relay.example,sol,sol-2026-01-01,false,,10,1,0,0,0,0.000028,100,,200,false,,,,,,,,,,,,false,,,,,0,0,,false,,,,,,\n" +
		rows[2].Time.Format(time.RFC3339) + ",codex,fast,relay,relay.example,sol,luna,true,high,2000,500,1000,4000,0,0.012500,3200,400,200,false,s1,,,,,123,,,,,,false,,,,,1000,0,,false,,,,,,\n"
	if b.String() != want {
		t.Fatalf("csv:\n%s\nwant:\n%s", b.String(), want)
	}
}

// Calls use the provider catalog when available, falling back to the maker
// for subscriptions and unknown routes. A reseller-only model is still priced
// for that reseller, while a model absent from both catalogs stays unpriced.
func TestSubscriptionListPrice(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	os.WriteFile(catalog.CachePath(), []byte(`{
	  "openai":{"id":"openai","models":{
	    "gpt-6-astra":{"id":"gpt-6-astra","cost":{"input":10,"output":50,"cache_read":1,"cache_write":12.5}},
	    "gpt-6-luna":{"id":"gpt-6-luna","cost":{"input":0.1,"output":0.5,"cache_read":0.01,"cache_write":0.125}}}},
	  "google":{"id":"google","models":{
	    "gemini-3.8-flash":{"id":"gemini-3.8-flash","cost":{"input":0.75,"output":3.75,"cache_read":0.075}}}},
	  "anthropic":{"id":"anthropic","models":{
	    "claude-opus-5-5":{"id":"claude-opus-5-5","cost":{"input":4,"output":20,"cache_read":0.2,"cache_write":5}}}},
	  "discount":{"id":"discount","models":{
	    "gpt-6-astra":{"id":"gpt-6-astra","cost":{"input":1,"output":2,"cache_read":0.01}},
	    "mystery-1":{"id":"mystery-1","cost":{"input":99,"output":99}}}}}`), 0o644)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "https://relay.example/v1", Catalog: "discount"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	calls := []struct {
		prov, model string
		want        float64
	}{
		{"codex", "gpt-6-astra", (1e6*10 + 1e5*50 + 1e6*1) / 1e6},
		{"codex", "gpt-6-luna", (1e6*0.1 + 1e5*0.5 + 1e6*0.01) / 1e6},
		{"copilot", "gemini-3.8-flash", (1e6*0.75 + 1e5*3.75 + 1e6*0.075) / 1e6},
		{"copilot", "gpt-6-luna", (1e6*0.1 + 1e5*0.5 + 1e6*0.01) / 1e6},
		{"claude", "claude-opus-5-5", (1e6*4 + 1e5*20 + 1e6*0.2) / 1e6},
		{"relay", "openai/gpt-6-astra", (1e6*1 + 1e5*2 + 1e6*0.01) / 1e6},
		{"relay", "gpt-6-astra", (1e6*1 + 1e5*2 + 1e6*0.01) / 1e6},
		{"a-deleted-relay", "gpt-6-astra", (1e6*10 + 1e5*50 + 1e6*1) / 1e6},
		{"relay", "mystery-1", (1e6*99 + 1e5*99) / 1e6},
		{"a-deleted-relay", "mystery-1", 0},
	}
	for i, c := range calls {
		Append(Record{Time: now.Add(-time.Duration(len(calls)-i) * time.Minute), Agent: "codex", Provider: c.prov, Model: c.model,
			Input: 1_000_000, Output: 100_000, CacheRead: 1_000_000, Status: 200})
	}
	rows, sum, _ := Ledger(Month, Filter{})
	if len(rows) != len(calls) {
		t.Fatalf("rows %d", len(rows))
	}
	total := 0.0
	for i, c := range calls {
		r := rows[len(calls)-1-i]
		if r.Model != c.model || r.Priced != (c.want > 0) || math.Abs(r.Cost-c.want) > 1e-9 {
			t.Errorf("%s/%s: priced=%v cost=%v, want %v", c.prov, c.model, r.Priced, r.Cost, c.want)
		}
		total += c.want
	}
	s := Summarize(Month)
	if s.Unpriced != 1 || math.Abs(s.Cost-total) > 1e-9 || math.Abs(sum.Cost-total) > 1e-9 {
		t.Fatalf("summary cost %v unpriced %d, ledger %v; want %v and 1", s.Cost, s.Unpriced, sum.Cost, total)
	}
	for _, m := range s.Models {
		if m.Model != "mystery-1" && (m.Unpriced != 0 || m.Cost == 0) {
			t.Errorf("model %s unpriced: %+v", m.ID, m.Totals)
		}
	}
}

// A call is counted at the price the user set for that provider and model,
// all four token tiers included: the ledger is where a wrong price becomes a
// wrong number, and a tier left at the catalogue's price would not show in
// the input and output columns alone.
func TestLedgerUsesTheStatedPrice(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	os.WriteFile(catalog.CachePath(), []byte(`{"openai":{"id":"openai","models":{"sol":{"id":"sol",`+
		`"cost":{"input":2,"output":8,"cache_read":0.5,"cache_write":2.5}}}}}`), 0o644)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "https://relay.example/v1"}); err != nil {
		t.Fatal(err)
	}
	// all four parts distinct from the catalogue's, so a tier counted at the
	// catalogue's price instead would move the total
	if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{
		"relay/sol": {Input: new(float64(0.2)), Output: new(float64(1)),
			CacheRead: new(float64(0.05)), CacheWrite: new(float64(0.25))},
	}}); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(Path()), 0o755)
	Append(Record{Time: time.Now(), Agent: "codex", Provider: "relay", Host: "relay.example",
		Model: "sol", Input: 1000, Output: 100, CacheRead: 2000, CacheWrite: 400, Status: 200})

	rows, sum, _ := Ledger(Month, Filter{})
	if len(rows) != 1 || !rows[0].Priced {
		t.Fatalf("rows %+v", rows)
	}
	// (1000*0.2 + 100*1 + 2000*0.05 + 400*0.25) / 1e6
	const want = 0.0005
	if math.Abs(rows[0].Cost-want) > 1e-12 || math.Abs(sum.Cost-want) > 1e-12 {
		t.Fatalf("row cost %v, total %v; want %v", rows[0].Cost, sum.Cost, want)
	}
}

// Overrides are isolated by provider and refresh cached pages when changed.
func TestLedgerConfiguredPricesAndRefresh(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	os.WriteFile(catalog.CachePath(), []byte(`{"openai":{"models":{"sol":{"id":"sol","cost":{"input":2,"output":8}}}},"discount":{"models":{"sol":{"id":"sol","cost":{"input":1,"output":2}}}}}`), 0o644)
	price := func(v float64) settings.ModelPrice {
		return settings.ModelPrice{Input: new(v), Output: new(v), CacheRead: new(v), CacheWrite: new(v)}
	}
	if err := provider.Save(provider.Provider{ID: "b", Name: "Relay", Key: "k", Chat: "https://relay.example/v1", Catalog: "discount"}); err != nil {
		t.Fatal(err)
	}
	cfg := settings.Settings{ModelPrices: map[string]settings.ModelPrice{"a/sol": price(0), "a/*": price(9), "b/*": price(3)}}
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(Path()), 0o755)
	for _, id := range []string{"a", "b", "unknown"} {
		Append(Record{Time: time.Now(), Provider: id, Model: "sol", Input: 1000000, Status: 200})
	}
	check := func(want map[string]float64) {
		t.Helper()
		rows, sum, _ := Ledger(Month, Filter{})
		page := QueryPage(Month, Filter{}, 0, 20)
		for _, got := range [][]Row{rows, page.Rows} {
			if len(got) != 3 {
				t.Fatalf("rows: %+v", got)
			}
			for _, r := range got {
				if !r.Priced || r.Cost != want[r.Provider] {
					t.Fatalf("%s priced=%v cost=%v want=%v", r.Provider, r.Priced, r.Cost, want[r.Provider])
				}
			}
		}
		total := want["a"] + want["b"] + want["unknown"]
		if sum.Cost != total || page.Sum.Cost != total {
			t.Fatalf("totals: ledger=%v page=%v want=%v", sum.Cost, page.Sum.Cost, total)
		}
	}
	check(map[string]float64{"a": 0, "b": 3, "unknown": 2})
	cfg.ModelPrices["a/sol"] = price(4)
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	check(map[string]float64{"a": 4, "b": 3, "unknown": 2})
	delete(cfg.ModelPrices, "a/sol")
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	check(map[string]float64{"a": 9, "b": 3, "unknown": 2})
	delete(cfg.ModelPrices, "a/*")
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	check(map[string]float64{"a": 2, "b": 3, "unknown": 2})
	delete(cfg.ModelPrices, "b/*")
	if err := settings.Save(cfg); err != nil {
		t.Fatal(err)
	}
	// Removing an override falls back to the relay's catalog, not the maker.
	check(map[string]float64{"a": 2, "b": 1, "unknown": 2})
}

// A row is judged against the id the call went out under, which on an
// Antigravity account is the variant of the model the effort picks and not
// the family it is one level of: a reply naming that variant is the model
// that was asked for, and a name given for the whole provider asks each
// level by its own id, which is the very name the reply names back. Read
// against the family instead, every level of it reads as another model
// having swapped in — in a report a user sets beside a bill.
func TestLedgerJudgesAnAntigravityCallByTheVariantItWentOutUnder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	// Antigravity's ids of one model at three levels, as its fetch left them
	var raw []catalog.Model
	for _, id := range []string{"flash-9-low", "flash-9-medium", "flash-9-high"} {
		raw = append(raw, catalog.Model{ID: id})
	}
	if err := catalog.SaveLive("antigravity", "", raw); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	if err := settings.Save(settings.Settings{ModelWires: map[string]string{"antigravity/*": "vendor-c/*"}}); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(Path()), 0o755)
	now := time.Now()
	for i, c := range []struct{ effort, level string }{
		{"high", "high"}, {"low", "low"},
		// with no effort asked for the family thinks at its default, which is
		// the highest of it
		{"", "high"},
	} {
		Append(Record{Time: now.Add(time.Duration(i) * time.Minute), Provider: "antigravity",
			Host: "antigravity.example", Model: "flash-9", Effort: c.effort,
			Served: "vendor-c/flash-9-" + c.level, Input: 10, Output: 1, Status: 200})
	}
	// a level the call did not go out at is another model answering
	Append(Record{Time: now.Add(4 * time.Minute), Provider: "antigravity",
		Host: "antigravity.example", Model: "flash-9", Effort: "high",
		Served: "vendor-c/flash-9-low", Input: 10, Output: 1, Status: 200})

	rows, sum, _ := Ledger(All, Filter{})
	page := QueryPage(All, Filter{}, 0, 100)
	for _, got := range [][]Row{rows, page.Rows} {
		if len(got) != 4 || !got[0].Swapped || got[1].Swapped || got[2].Swapped || got[3].Swapped {
			t.Fatalf("ledger/page lost effort-aware model comparison: %+v", got)
		}
	}
	if len(rows) != 4 || sum.Calls != 4 {
		t.Fatalf("rows %d, %+v", len(rows), rows)
	}
	// newest first: the swap, then the three levels
	if !rows[0].Swapped {
		t.Errorf("a relay that answered with another level's id is read as no swap: %+v", rows[0])
	}
	for _, row := range rows[1:] {
		if row.Swapped {
			t.Errorf("the call went out at %q and was answered with %q, which is that very model: %+v", row.Effort, row.Served, row)
		}
	}
}

// Antigravity answers a call that went out as a level of a model with the
// model's own name in modelVersion (#462: gemini-3.8-flash at medium went
// out as gemini-3.8-flash-medium and the reply named gemini-3.8-flash),
// which is the model asked for at the level asked for, not another one
// swapped in; a reply naming another level still is.
func TestLedgerAntigravityReplyNamingTheFamilyIsNoSwap(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	var raw []catalog.Model
	for _, id := range []string{"flash-9-low", "flash-9-medium", "flash-9-high", "flash-9-extra-low"} {
		raw = append(raw, catalog.Model{ID: id})
	}
	if err := catalog.SaveLive("antigravity", "", raw); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	os.MkdirAll(filepath.Dir(Path()), 0o755)
	now := time.Now()
	for i, c := range []struct{ effort, served string }{
		{"medium", "flash-9"}, {"minimal", "flash-9"}, {"", "models/flash-9"}, {"low", "flash-9-low"},
		{"medium", "flash-9-high"}, // another level answered: a swap
	} {
		Append(Record{Time: now.Add(time.Duration(i) * time.Minute), Provider: "antigravity",
			Host: "antigravity.example", Model: "flash-9", Effort: c.effort,
			Served: c.served, Input: 10, Output: 1, Status: 200})
	}
	rows, _, _ := Ledger(All, Filter{})
	page := QueryPage(All, Filter{}, 0, 100)
	for _, got := range [][]Row{rows, page.Rows} {
		if len(got) != 5 {
			t.Fatalf("rows %d: %+v", len(got), got)
		}
		if !got[0].Swapped {
			t.Errorf("another level answering is a swap: %+v", got[0])
		}
		for _, row := range got[1:] {
			if row.Swapped {
				t.Errorf("flash-9 at %q answered as %q is the model asked for: %+v", row.Effort, row.Served, row)
			}
		}
	}
	if !Swapped("flash-9-medium", "flash-8") || !Swapped("flash-9-medium", "flash-9-high") {
		t.Error("another model or level is still a swap")
	}
}

// A relay that sells a model under a name of its own (moonshot-kimi-k3)
// answers with the model's own name (kimi-k3), which the record keeps as
// served: a call no price is known for by the name asked is priced as the
// one that answered, at the same provider (#1498, liuweifeng). A model
// with a price of its own keeps it, a zero the user set included, however
// its reply names itself.
func TestLedgerPricesARenamedModelAsTheOneServed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	os.WriteFile(catalog.CachePath(), []byte(`{"moonshotai":{"id":"moonshotai","models":{"kimi-k3":{"id":"kimi-k3",`+
		`"cost":{"input":3,"output":15,"cache_read":0.3,"cache_write":3}}}},`+
		`"openai":{"id":"openai","models":{"sol":{"id":"sol","cost":{"input":2,"output":8}}}}}`), 0o644)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	if err := provider.Save(provider.Provider{ID: "relay-a", Name: "Relay A", Key: "k", Chat: "https://relay.example/v1"}); err != nil {
		t.Fatal(err)
	}
	free := new(float64(0))
	if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{
		"relay-a/house-free": {Input: free, Output: free, CacheRead: free, CacheWrite: free},
	}}); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(Path()), 0o755)
	now := time.Now()
	// the reporter's record, as the gateway wrote it
	Append(Record{Time: now, Provider: "relay-a", Model: "moonshot-kimi-k3", Requested: "relay-a/moonshot-kimi-k3",
		Served: "kimi-k3", Input: 74, Output: 227, CacheRead: 288256, CacheWrite: 512, Status: 200})
	// priced by its own name, answered as kimi-k3 all the same: the vendor
	// really served another model than the one asked for (no relay's rename
	// reads in either name), so the call is priced as kimi-k3, what the
	// vendor billed (#5340)
	Append(Record{Time: now.Add(-time.Second), Provider: "relay-a", Model: "sol", Served: "kimi-k3", Input: 1000000, Status: 200})
	// set free by the user
	Append(Record{Time: now.Add(-2 * time.Second), Provider: "relay-a", Model: "house-free", Served: "kimi-k3", Input: 1000000, Status: 200})
	// no price by either name
	Append(Record{Time: now.Add(-3 * time.Second), Provider: "relay-a", Model: "mystery", Served: "mystery-2", Input: 1000000, Status: 200})

	rows, _, _ := Ledger(Month, Filter{})
	page := QueryPage(Month, Filter{}, 0, 20)
	for _, got := range [][]Row{rows, page.Rows} {
		if len(got) != 4 {
			t.Fatalf("rows: %+v", got)
		}
		cost := map[string]float64{}
		priced := map[string]bool{}
		for _, r := range got {
			cost[r.Model], priced[r.Model] = r.Cost, r.Priced
		}
		// (74*3 + 227*15 + 288256*0.3 + 512*3) / 1e6
		if want := 0.0916398; !priced["moonshot-kimi-k3"] || math.Abs(cost["moonshot-kimi-k3"]-want) > 1e-9 {
			t.Fatalf("renamed: priced=%v cost=%v, want %v", priced["moonshot-kimi-k3"], cost["moonshot-kimi-k3"], want)
		}
		if !priced["sol"] || cost["sol"] != 3 {
			t.Fatalf("sol: priced=%v cost=%v, want the model that served it (kimi-k3) at 3", priced["sol"], cost["sol"])
		}
		if !priced["house-free"] || cost["house-free"] != 0 {
			t.Fatalf("house-free: priced=%v cost=%v, want the user's 0", priced["house-free"], cost["house-free"])
		}
		if priced["mystery"] {
			t.Fatalf("mystery priced at %v", cost["mystery"])
		}
	}
}

// A call the vendor genuinely answered with another model than the one
// asked for — the swap the ledger marks, no relay's rename in either name
// (#5340) — is priced as the model that served it: the vendor billed for
// the one that ran, a provider-side downgrade included (claude-opus-5-5
// asked, claude-opus-5 served). A price the user set for the model that
// served it says what that call cost, and one set for the model asked for,
// 0 included, still wins over both; a served model with no price leaves
// the asked-for one's standing, and a renamed one keeps pricing as before.
func TestLedgerPricesASwappedCallAsTheModelThatServed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	os.WriteFile(catalog.CachePath(), []byte(`{"anthropic":{"id":"anthropic","models":{"luna":{"id":"luna",`+
		`"cost":{"input":3,"output":30}}}},`+
		`"openai":{"id":"openai","models":{"sol":{"id":"sol","cost":{"input":2,"output":8}}}},`+
		`"moonshotai":{"id":"moonshotai","models":{"moonshot-kimi-k3":{"id":"moonshot-kimi-k3",`+
		`"cost":{"input":5,"output":50}},"kimi-k3":{"id":"kimi-k3","cost":{"input":9,"output":90}}}}}`), 0o644)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "https://relay.example/v1"}); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(Path()), 0o755)
	now := time.Now()
	// asked for sol, the vendor ran luna and said so
	Append(Record{Time: now, Provider: "relay", Model: "sol", Requested: "sol", Served: "luna",
		Input: 1000000, Output: 1000000, Status: 200})
	// a served model no catalog prices: the asked-for one's price stands
	Append(Record{Time: now.Add(-time.Second), Provider: "relay", Model: "sol", Requested: "sol", Served: "nobody",
		Input: 1000000, Status: 200})
	// a relay's rename: moonshot-kimi-k3 answered as kimi-k3 is the model
	// asked for, whose own price stands though the served one is priced too
	Append(Record{Time: now.Add(-2 * time.Second), Provider: "relay", Model: "moonshot-kimi-k3", Requested: "moonshot-kimi-k3", Served: "kimi-k3",
		Input: 1000000, Status: 200})
	check := func(want map[string]float64) {
		t.Helper()
		rows, _, _ := Ledger(Month, Filter{})
		page := QueryPage(Month, Filter{}, 0, 20)
		for _, got := range [][]Row{rows, page.Rows} {
			if len(got) != 3 {
				t.Fatalf("rows: %+v", got)
			}
			cost := map[string]float64{}
			priced := map[string]bool{}
			for _, r := range got {
				cost[r.Served], priced[r.Served] = r.Cost, r.Priced
			}
			for served, w := range want {
				if !priced[served] || math.Abs(cost[served]-w) > 1e-9 {
					t.Fatalf("served %s: priced=%v cost=%v, want %v", served, priced[served], cost[served], w)
				}
			}
		}
	}
	at := func(v float64) *float64 { return &v }
	// luna's own list price: 1M in and 1M out at $3 and $30; the served
	// model with none at sol's; the renamed one at its own
	check(map[string]float64{"luna": 33, "nobody": 2, "kimi-k3": 5})
	// the price the user set for the model that served it is what it costs
	if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{
		"relay/luna": {Input: at(7), Output: at(7), CacheRead: at(7), CacheWrite: at(7)},
	}}); err != nil {
		t.Fatal(err)
	}
	check(map[string]float64{"luna": 14, "nobody": 2, "kimi-k3": 5})
	// and the price the user set for the model asked for, 0 included, wins
	// over everything the reply named
	if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{
		"relay/luna": {Input: at(7), Output: at(7), CacheRead: at(7), CacheWrite: at(7)},
		"relay/sol":  {Input: at(0), Output: at(0), CacheRead: at(0), CacheWrite: at(0)},
	}}); err != nil {
		t.Fatal(err)
	}
	check(map[string]float64{"luna": 0, "nobody": 0, "kimi-k3": 5})
	// a model the user sends under the served one's name (ModelWires) was
	// answered as asked, not swapped: it keeps its own price, $2 and $8
	if err := settings.Save(settings.Settings{ModelWires: map[string]string{"relay/sol": "luna"}}); err != nil {
		t.Fatal(err)
	}
	check(map[string]float64{"luna": 10, "nobody": 2, "kimi-k3": 5})
}

// A model models.dev lists only under another id is priced as that entry,
// by its canonical_model_id, though the reply names it as asked and so
// gives no served name to fall back on (#1520, liuweifeng): WorkBuddy's
// deepseek-v4.1-flash is DeepSeek's deepseek-flash. The entries are
// models.dev's bytes of 2026-10-10.
func TestLedgerPricesAModelListedUnderItsCanonicalID(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	os.WriteFile(catalog.CachePath(), []byte(`{"deepseek":{"id":"deepseek","models":{"deepseek-flash":{"id":"deepseek-flash","name":"DeepSeek V4.1 Flash","description":"DeepSeek V4.1 Flash model for reasoning and agentic coding","family":"deepseek-flash","attachment":true,"reasoning":true,"reasoning_options":[{"type":"toggle"},{"type":"effort","values":["low","high","max"]}],"tool_call":true,"interleaved":{"field":"reasoning_content"},"structured_output":true,"temperature":true,"knowledge":"2025-05","release_date":"2026-09-10","last_updated":"2026-09-10","modalities":{"input":["text","image"],"output":["text"]},"open_weights":true,"limit":{"context":1000000,"output":393216},"cost":{"input":0.15,"output":0.6,"reasoning":0.6,"cache_read":0.003},"canonical_model_id":"deepseek/deepseek-v4.1-flash"},
"deepseek-v4-pro":{"id":"deepseek-v4-pro","name":"DeepSeek V4 Pro","description":"DeepSeek V4 Pro snapshot with million-token context and support for thinking and non-thinking modes","family":"deepseek-thinking","attachment":false,"reasoning":true,"reasoning_options":[{"type":"toggle"},{"type":"effort","values":["low","high","max"]}],"tool_call":true,"interleaved":{"field":"reasoning_content"},"structured_output":true,"temperature":true,"release_date":"2026-08-12","last_updated":"2026-08-22","modalities":{"input":["text"],"output":["text"]},"open_weights":true,"limit":{"context":1000000,"output":393216},"cost":{"input":0.66,"output":1.98,"reasoning":1.98,"cache_read":0.022},"canonical_model_id":"deepseek/deepseek-v4-pro-0813"}}}}`), 0o644)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	for _, m := range []string{"deepseek-v4.1-flash", "deepseek-v4-pro"} {
		if _, ok := provider.EffectivePriceIn(settings.Load(), "workbuddy", m); !ok {
			t.Errorf("workbuddy/%s: no price", m)
		}
	}
	os.MkdirAll(filepath.Dir(Path()), 0o755)
	// the reporter's record, as the gateway wrote it
	Append(Record{Time: time.Now(), Provider: "workbuddy", Model: "deepseek-v4.1-flash", Requested: "workbuddy/deepseek-v4.1-flash",
		Served: "deepseek-v4.1-flash", Input: 73723, Output: 2612, CacheRead: 124288, Status: 200})

	rows, _, _ := Ledger(Month, Filter{})
	page := QueryPage(Month, Filter{}, 0, 20)
	for _, got := range [][]Row{rows, page.Rows} {
		if len(got) != 1 {
			t.Fatalf("rows: %+v", got)
		}
		// (73723*0.15 + 2612*0.6 + 124288*0.003) / 1e6
		if want := 0.012998514; !got[0].Priced || math.Abs(got[0].Cost-want) > 1e-9 {
			t.Fatalf("priced=%v cost=%v, want %v", got[0].Priced, got[0].Cost, want)
		}
	}
}

// A record inside one of its provider's rate windows (#2463) is priced at
// that window's rate at the record's own time, one outside at the base,
// and one Pricer holds the base and the windows across the boundary: the
// two sides of it price apart within one page.
func TestPricerRateWindows(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	// sol at $2 a million in, $8 out
	os.MkdirAll(filepath.Dir(catalog.CachePath()), 0o755)
	os.WriteFile(catalog.CachePath(), []byte(`{"anthropic":{"id":"anthropic","models":{"sol":{"id":"sol","cost":{"input":2,"output":8,"cache_read":0.5,"cache_write":2.5}},"flat":{"id":"flat","cost":{"input":4,"output":12}}}}}`), 0o644)
	catalog.Reset()
	t.Cleanup(catalog.Reset)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "https://relay.example/v1",
		RateWindows: []provider.RateWindow{{Start: "09:00", End: "12:00", Rate: 3, Models: []string{"sol"}}}}); err != nil {
		t.Fatal(err)
	}
	day := time.Now()
	in := func(h, m int) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, time.Local)
	}
	rec := func(model string, at time.Time) Record {
		return Record{Time: at, Agent: "codex", Provider: "relay", Model: model, Input: 1e6, Status: 200}
	}
	price := Pricer()
	peak, off := price(rec("sol", in(10, 0))), price(rec("sol", in(15, 0)))
	if peak == nil || off == nil {
		t.Fatal("both prices known")
	}
	// $2 a million in, the peak window's 3 makes $6, and the same base
	// price under the earlier call stays $2 after the later one: the rate
	// is the record's own, not the last one priced
	if c := peak.Cost(1e6, 0, 0, 0); c != 6 {
		t.Fatalf("inside 09:00-12:00: $%v", c)
	}
	if c := off.Cost(1e6, 0, 0, 0); c != 2 {
		t.Fatalf("outside the window, after one inside: $%v", c)
	}
	// the boundary itself: in at the start, out at the end
	if c := price(rec("sol", in(9, 0))).Cost(1e6, 0, 0, 0); c != 6 {
		t.Fatalf("at the start: $%v", c)
	}
	if c := price(rec("sol", in(12, 0))).Cost(1e6, 0, 0, 0); c != 2 {
		t.Fatalf("at the end: $%v", c)
	}
	if c := price(rec("flat", in(10, 0))).Cost(1e6, 0, 0, 0); c != 4 {
		t.Fatalf("flat sibling in the peak window: $%v, want $4", c)
	}
}
