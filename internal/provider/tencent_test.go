package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
)

const (
	tcPlanChat = "https://tokenhub.tencentmaas.com/plan/v3"
	tcPlanMsgs = "https://tokenhub.tencentmaas.com/plan/anthropic"
	// where Token Plan 个人版 was before Tencent moved it (ysm119)
	tcOldPlanChat = "https://api.lkeap.cloud.tencent.com/plan/v3"
	tcOldPlanMsgs = "https://api.lkeap.cloud.tencent.com/plan/anthropic"
	tcPlanKeys    = "https://console.cloud.tencent.com/tokenhub/tokenplan"
	tcPlanDocs    = "https://cloud.tencent.com/document/product/1823/130060"
	tcCNHost      = "https://tokenhub.tencentmaas.com"
	tcCNKeys      = "https://console.cloud.tencent.com/tokenhub/apikey"
	tcCNDocs      = "https://cloud.tencent.com/document/product/1823/130078"
	tcIntlHost    = "https://tokenhub-intl.tencentmaas.com"
	tcIntlKeys    = "https://console.tencentcloud.com/tokenhub/apikey"
	tcIntlDocs    = "https://www.tencentcloud.com/document/product/1300/78939"
)

// tcRegions are Tencent Cloud's three, as the three presets they were
// before (Jorben on Discord) gave them: the old id, the region it is now,
// and what a provider there is made with.
var tcRegions = []struct {
	old, region                string
	chat, responses, anthropic string
	catalog, keys, website     string
}{
	{"tencent-token-plan", "plan", tcPlanChat, tcPlanChat, tcPlanMsgs, "tencent-token-plan, tencent-tokenhub", tcPlanKeys, tcPlanDocs},
	{"tencent-tokenhub-cn", "cn", tcCNHost + "/v1", tcCNHost + "/v1", tcCNHost, "tencent-tokenhub", tcCNKeys, tcCNDocs},
	{"tencent-tokenhub", "intl", tcIntlHost + "/v1", tcIntlHost + "/v1", tcIntlHost, "tencent-tokenhub", tcIntlKeys, tcIntlDocs},
}

// A provider added under any of the three presets Tencent Cloud was keeps
// working with nothing done: its id, key, endpoints, models, catalog
// (names and prices), key page and docs as they were, the routing group
// naming it finding it, and the add sheet counting it as Tencent Cloud's;
// a save from the editor (which sends no key page or docs) keeps them,
// and moving it to another region takes that region's.
func TestTencentCloudOldPresetsKeepWorking(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	// providers.json as an older magpie wrote it
	old := `{"providers":[
{"id":"tencent-token-plan","name":"Tencent Cloud Token Plan","icon":"tencentcloud-color","preset":"tencent-token-plan","key":"sk-tp-plan",
 "chat":"` + tcOldPlanChat + `","anthropic":"` + tcOldPlanMsgs + `","models":["glm-5.3","hy3"],"website":"` + tcPlanDocs + `","keysUrl":"` + tcPlanKeys + `"},
{"id":"tencent-tokenhub-cn","name":"Tencent Cloud TokenHub (China)","icon":"tencentcloud-color","preset":"tencent-tokenhub-cn","key":"sk-cn",
 "chat":"` + tcCNHost + `/v1","responses":"` + tcCNHost + `/v1","anthropic":"` + tcCNHost + `","models":["hy3","deepseek-v4-pro"],"catalog":"tencent-tokenhub","website":"` + tcCNDocs + `","keysUrl":"` + tcCNKeys + `"},
{"id":"tencent-tokenhub","name":"Tencent Cloud TokenHub","icon":"tencentcloud-color","preset":"tencent-tokenhub","key":"sk-intl",
 "chat":"` + tcIntlHost + `/v1","responses":"` + tcIntlHost + `/v1","anthropic":"` + tcIntlHost + `","models":["hy3"],"catalog":"tencent-tokenhub","website":"` + tcIntlDocs + `","keysUrl":"` + tcIntlKeys + `"}],
"groups":[{"id":"hy","name":"Hy","members":["tencent-token-plan/hy3","tencent-tokenhub-cn/hy3","tencent-tokenhub/hy3"]}]}`
	if err := os.MkdirAll(filepath.Dir(Path()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	keys := map[string]string{"tencent-token-plan": "sk-tp-plan", "tencent-tokenhub-cn": "sk-cn", "tencent-tokenhub": "sk-intl"}
	models := map[string][]string{"tencent-token-plan": {"glm-5.3", "hy3"}, "tencent-tokenhub-cn": {"hy3", "deepseek-v4-pro"}, "tencent-tokenhub": {"hy3"}}
	check := func(when string) {
		t.Helper()
		for _, c := range tcRegions {
			p, err := Find(c.old)
			if err != nil {
				t.Fatalf("%s: %s: %v", when, c.old, err)
			}
			if p.ID != c.old || p.Preset != "tencent-cloud" || p.Key != keys[c.old] || !slices.Equal(p.Models, models[c.old]) ||
				p.Chat != c.chat || p.Responses != c.responses || p.Anthropic != c.anthropic ||
				p.Catalog != c.catalog || p.KeysURL != c.keys || p.Website != c.website || p.Icon != "tencentcloud-color" {
				t.Fatalf("%s: %s: %+v", when, c.old, p)
			}
			// the plan's own models before its list, TokenHub none of them
			if got := p.planModels(nil); (c.region == "plan") != (len(got) > 0) {
				t.Fatalf("%s: %s's models: %+v", when, c.old, got)
			}
			// its region, as the editor shows it
			if r := p.regionOf(Preset(p.Preset)); r == nil || r.ID != c.region {
				t.Fatalf("%s: %s at %+v", when, c.old, r)
			}
		}
		// the routing group naming each by its id finds all three
		_, ms, ok := FindGroup(GroupPrefix + "hy")
		if !ok || len(ms) != 3 {
			t.Fatalf("%s: group: %v %+v", when, ok, ms)
		}
		for i, c := range tcRegions {
			if ms[i].Provider.ID != c.old || ms[i].Model != "hy3" || ms[i].Provider.Chat != c.chat {
				t.Fatalf("%s: member %d: %+v", when, i, ms[i])
			}
		}
	}
	check("read")
	// the editor's Save: the provider's own fields, no key page or docs
	for _, c := range tcRegions {
		p, _ := Find(c.old)
		p.Website, p.KeysURL = "", ""
		if err := Save(*p); err != nil {
			t.Fatal(err)
		}
	}
	check("saved")

	// a plan moved to pay as you go in the editor takes TokenHub's key
	// page, docs and catalog, and back again the plan's
	p, _ := Find("tencent-token-plan")
	p.Chat, p.Responses, p.Anthropic, p.Website, p.KeysURL = tcIntlHost+"/v1", tcIntlHost+"/v1", tcIntlHost, "", ""
	if n := normalize(*p); n.Catalog != "tencent-tokenhub" || n.KeysURL != tcIntlKeys || n.Website != tcIntlDocs {
		t.Fatalf("to pay as you go: %+v", n)
	}
	p, _ = Find("tencent-tokenhub-cn")
	p.Chat, p.Responses, p.Anthropic, p.Website, p.KeysURL = tcPlanChat, "", tcPlanMsgs, "", ""
	if n := normalize(*p); n.Catalog != tcRegions[0].catalog || n.KeysURL != tcPlanKeys || n.Website != tcPlanDocs {
		t.Fatalf("to the plan: %+v", n)
	}
	// a catalog the user gave stays wherever it is
	p.Catalog = "deepseek"
	if n := normalize(*p); n.Catalog != "deepseek" {
		t.Fatalf("own catalog: %q", n.Catalog)
	}
}

// The plans' models are Tencent's model tables (big_yooooo on X, 11-28:
// the list was out of date): 130060's 通用 and Hy tables and 130659's
// 广州 one for China, 130659's 新加坡 one for Singapore, as updated
// 2026-11-25. A model Tencent took off (minimax-m2.7, 11-17) or takes off
// within two weeks (hy4-preview, deepseek-v4-flash-202605) is left out,
// and so are ids no table has any more.
func TestTencentPlanModelsAsDocumented(t *testing.T) {
	pr := Preset("tencent-cloud")
	want := map[string][]string{
		"plan": {"tc-code-latest", "auto", "hy4", "hy4-flash", "hy3",
			"glm-5.4", "glm-5.3", "glm-5.3-flash", "glm-5.3-flashx", "glm-5.2",
			"kimi-k3.1-pro", "kimi-k3.1-pro-highspeed", "kimi-k3", "kimi-k2.7-code", "kimi-k2.7-code-highspeed", "kimi-k2.6",
			"deepseek-v4.1-flash-1017", "deepseek-v4.1-flash", "deepseek-v4-pro", "deepseek-v4-pro-0813", "deepseek-v4-pro-202606",
			"minimax-m3.1-flash", "minimax-m3", "mimo-v2.6-pro", "mimo-v2.6-flash"},
		"enterprise-intl": {"auto", "hy4", "hy4-flash",
			"glm-5.3", "glm-5.3-flash", "glm-5.3-flashx", "glm-5.2",
			"kimi-k3.1-pro", "kimi-k3.1-pro-highspeed", "kimi-k3", "kimi-k2.7-code", "kimi-k2.7-code-highspeed",
			"deepseek-v4.1-flash-1017", "deepseek-v4.1-flash", "deepseek-v4-pro", "deepseek-v4-pro-0813", "deepseek-v4-pro-202606",
			"minimax-m3.1-flash", "minimax-m3", "mimo-v2.6-pro", "mimo-v2.6-flash"},
	}
	gone := []string{"hy4-preview", "minimax-m2.7", "deepseek-v4-flash-202605", "deepseek-v4-flash-0731", "glm-5.1", "glm-5"}
	got := map[string][]string{}
	for _, r := range pr.Regions {
		if r.Models != nil {
			got[r.ID] = r.Models
		}
	}
	if len(got) != len(want) {
		t.Fatalf("regions with models: %v", got)
	}
	for id, w := range want {
		if !slices.Equal(got[id], w) {
			t.Errorf("%s:\n got %q\nwant %q", id, got[id], w)
		}
		for _, g := range gone {
			if slices.Contains(got[id], g) {
				t.Errorf("%s still gives %s", id, g)
			}
		}
	}
	// Singapore sells less than China, never a model China hasn't
	for _, m := range got["enterprise-intl"] {
		if !slices.Contains(got["plan"], m) {
			t.Errorf("Singapore's %s isn't China's", m)
		}
	}
}

// The plan's own /models comes first: a list it answers is the
// provider's, whole, and the documented models stand in only when it
// answers none.
func TestTencentPlanListBeforeDocumented(t *testing.T) {
	azureHome(t)
	var lists bool
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/plan/v3/models" || !lists {
			http.NotFound(rw, r)
			return
		}
		rw.Write([]byte(`{"object":"list","data":[{"id":"glm-5.4","object":"model"},{"id":"hy5","object":"model"}]}`))
	}))
	defer srv.Close()
	p := Provider{ID: "tc", Name: "Tencent Cloud", Preset: "tencent-cloud", Key: "sk-tp-x",
		Chat: srv.URL + "/plan/v3", Responses: srv.URL + "/plan/v3", Anthropic: srv.URL + "/plan/anthropic"}
	if r := p.regionOf(Preset("tencent-cloud")); r == nil || r.ID != "plan" {
		t.Fatalf("at %+v", r)
	}
	ids := func(ms []catalog.Model) (out []string) {
		for _, m := range ms {
			out = append(out, m.ID)
		}
		return out
	}
	// none listed (a 404): the fetch fails, and the plan's documented
	// models stand in
	if ms, err := p.Fetch(context.Background()); err == nil {
		t.Logf("no list: fetch gave %v", ids(ms))
	}
	if got := ids(p.planModels(nil)); len(got) == 0 || got[0] != "tc-code-latest" || !slices.Contains(got, "glm-5.4") || slices.Contains(got, "hy4-preview") {
		t.Fatalf("documented: %v", got)
	}
	lists = true
	ms, err := p.Fetch(context.Background())
	if err != nil || !slices.Equal(ids(catalog.Chat(ms)), []string{"glm-5.4", "hy5"}) {
		t.Fatalf("listed: %v %v", ids(ms), err)
	}
}
