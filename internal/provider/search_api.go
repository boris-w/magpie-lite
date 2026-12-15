package provider

// Search APIs answer a model's web search when no provider can (#419):
// Tavily, Brave Search, Exa, Firecrawl, You.com, DeepSeek, Ollama,
// Volcengine's Doubao Search, Tencent Cloud's Yuanbao Search, TinyFish,
// Jina, Context.dev, a SearXNG of the user's. They are kept in
// providers.json beside the providers, their keys with theirs.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// SearchAPI is a web search API the user gave magpie a key to.
type SearchAPI struct {
	Vendor string `json:"vendor"` // one of SearchVendors
	// Key is its key, or several separated by commas (Keys), each tried
	// when the one before is refused (#1477): the keys that are on, so a
	// magpie that knows no KeyList asks just those.
	Key string `json:"key,omitempty"`
	// KeyList is every key in the list's order, those switched off too
	// (辰林鸭~ on Discord: keys added, removed, put in order and switched
	// off one by one). It is kept only while a key is off; Key alone is
	// the list when every key is on (SearchKeys).
	KeyList []SearchKey `json:"keyList,omitempty"`
	// Pick is how a search picks among several keys: "" takes them in
	// turn (SearchPickTurns), each search the next one; SearchPickOrder
	// asks the first until it is refused, then the next (SlouchyQuill on
	// Discord). Either way a key refused lately is asked last.
	Pick string `json:"pick,omitempty"`
	// URL is where it is: a SearXNG's own, or another address for one of
	// the others (a Firecrawl run by the user); empty is the vendor's.
	URL string `json:"url,omitempty"`
	// Off keeps it, key and all, out of every search until it is switched
	// on again (#2286): to try one API alone, or rest one whose credit is
	// nearly spent, without taking its key away.
	Off bool `json:"off,omitempty"`
	// Mix asks it together with the other search APIs marked so, at once,
	// and gives the model their pages merged, a page two of them found
	// once (#2845): no one API was best on every kind of question, and
	// their pages together found more than any alone. With fewer than two
	// such APIs that can be asked, a search goes in order as before.
	Mix bool `json:"mix,omitempty"`
}

// How a search picks among a search API's keys (SearchAPI.Pick).
const (
	SearchPickTurns = ""      // in turn, each search the next key
	SearchPickOrder = "order" // the first until it is refused
)

// SearchVendor is a search API magpie can ask.
type SearchVendor struct {
	ID, Name string
	Base     string // its address, "" for one the user runs
	KeysURL  string // where its keys are made
	// KeyOptional: it answers with no key too (a SearXNG; You.com's free
	// search, YouFreeSearch)
	KeyOptional bool
	// Paths are what magpie puts after its base URL to search (the
	// gateway's askSearchAPI): a base URL given ending in one of them is
	// that base, so the path isn't asked twice (/search/search, #509)
	Paths []string
}

// WantsURL is whether the user must give its address (a SearXNG's, or a
// plugin's that asked for one).
func (v SearchVendor) WantsURL() bool { return v.Base == "" }

// YouFreeSearch is You.com's search that takes no key (#1626): 100
// searches a day for each address, then 429. With a key, You.com is
// asked at its Base, ydc-index.io, instead.
const YouFreeSearch = "https://api.you.com/v1/agents/search"

// SearchVendors are the search APIs magpie can ask, in the order offered.
var SearchVendors = []SearchVendor{
	{ID: "tavily", Name: "Tavily", Base: "https://api.tavily.com", KeysURL: "https://app.tavily.com/home", Paths: []string{"/search"}},
	{ID: "brave", Name: "Brave Search", Base: "https://api.search.brave.com", KeysURL: "https://api-dashboard.search.brave.com/app/keys", Paths: []string{"/res/v1/web/search"}},
	{ID: "exa", Name: "Exa", Base: "https://api.exa.ai", KeysURL: "https://dashboard.exa.ai/api-keys", Paths: []string{"/search"}},
	{ID: "firecrawl", Name: "Firecrawl", Base: "https://api.firecrawl.dev", KeysURL: "https://www.firecrawl.dev/app/api-keys", Paths: []string{"/v2/search"}},
	{ID: "you", Name: "You.com", Base: "https://ydc-index.io", KeysURL: "https://you.com/platform", KeyOptional: true, Paths: []string{"/v1/search", "/v1/agents/search"}},
	{ID: "deepseek", Name: "DeepSeek", Base: "https://api.deepseek.com", KeysURL: "https://platform.deepseek.com/api_keys", Paths: []string{"/v1/tools/search"}},
	// Ollama's web search, with an ollama.com account key (the one
	// ollama-cloud takes)
	{ID: "ollama", Name: "Ollama", Base: "https://ollama.com", KeysURL: "https://ollama.com/settings/keys", Paths: []string{"/api/web_search"}},
	// Volcengine's Doubao Search Custom (豆包搜索 Custom版, once 联网搜索 /
	// 融合信息搜索), with an API key from its console (CyberCaius on Discord)
	{ID: "volcengine", Name: "Doubao Search (Volcengine)", Base: "https://open.feedcoopapi.com", KeysURL: "https://console.volcengine.com/search-infinity/api-key", Paths: []string{"/search_api/web_search"}},
	// Tencent Cloud's Yuanbao Search (元宝搜索, wsa) by its service API
	// key (服务 API KEY 方式, cloud.tencent.com/document/product/1806/130615),
	// made in its console's 概览 › 服务 API KEY 方式 (plugins#509)
	{ID: "wsa", Name: "Yuanbao Search (Tencent Cloud)", Base: "https://api.wsa.cloud.tencent.com", KeysURL: "https://console.cloud.tencent.com/wsapi/index", Paths: []string{"/SearchPro"}},
	// TinyFish's Search API (docs.tinyfish.ai/search-api/reference): a
	// GET at its root (/), keys from agent.tinyfish.ai/api-keys (Niapyaya
	// on X)
	{ID: "tinyfish", Name: "TinyFish", Base: "https://api.search.tinyfish.ai", KeysURL: "https://agent.tinyfish.ai/api-keys", Paths: []string{"/"}},
	// Jina Reader's s.jina.ai search (s.jinaai.cn in China, jina-ai/reader#1237)
	{ID: "jina", Name: "Jina", Base: "https://s.jina.ai", KeysURL: "https://jina.ai/api-dashboard/key-manager", Paths: []string{"/"}},
	// Context.dev's Web Search (docs.context.dev/api-reference/web-scraping/
	// search, #9260): POST /v1/web/search, a key from its dashboard as
	// Bearer (1,000 free credits a month, a credit for each 10 results),
	// or none: a search with no key is rate limited and never billed
	// (docs.context.dev/keyless)
	{ID: "contextdev", Name: "Context.dev", Base: "https://api.context.dev", KeysURL: "https://www.context.dev/dashboard/api-keys", KeyOptional: true, Paths: []string{"/v1/web/search"}},
	{ID: "searxng", Name: "SearXNG", KeyOptional: true, Paths: []string{"/search"}},
}

// AllSearchVendors are SearchVendors and the search APIs the plugins that
// are on give (their search hook), after them. A plugin note that can't be
// read adds none.
func AllSearchVendors() []SearchVendor {
	return slices.Clone(SearchVendors)
}

// SearchVendorOf is the vendor by its id: one of magpie's, or a plugin's.
func SearchVendorOf(id string) (SearchVendor, bool) {
	i := slices.IndexFunc(SearchVendors, func(v SearchVendor) bool { return v.ID == id })
	if i >= 0 {
		return SearchVendors[i], true
	}
	return SearchVendor{}, false
}

// Keys are the keys in Key: one, or several the user gave separated by
// commas, spaces or lines, each once, in the order given.
func (a SearchAPI) Keys() []string {
	var out []string
	for _, k := range strings.FieldsFunc(a.Key, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r' }) {
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// SearchKey is one key in a search API's list: off, it is kept and never
// asked.
type SearchKey struct {
	Key string `json:"key"`
	Off bool   `json:"off,omitempty"`
}

// SearchKeyRef is how a page names one key without holding it: a hash
// of it, the same on every computer.
func SearchKeyRef(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8])
}

// SearchKeys is every key of the API in its list's order, each on or
// off. KeyList is the list while its keys that are on are Key's; a Key
// written by something that knows no KeyList (an older magpie, or one
// it syncs with) wins: its keys are the ones on, in its order, and a
// key the list has off that Key doesn't name stays, off, after them.
func (a SearchAPI) SearchKeys() []SearchKey {
	on := a.Keys()
	var listOn []string
	for _, k := range a.KeyList {
		if !k.Off {
			listOn = append(listOn, k.Key)
		}
	}
	out := []SearchKey{}
	if len(a.KeyList) > 0 && slices.Equal(listOn, on) {
		for _, k := range a.KeyList {
			if k.Key != "" && !slices.ContainsFunc(out, func(x SearchKey) bool { return x.Key == k.Key }) {
				out = append(out, k)
			}
		}
		return out
	}
	for _, k := range on {
		out = append(out, SearchKey{Key: k})
	}
	for _, k := range a.KeyList {
		if k.Off && k.Key != "" && !slices.ContainsFunc(out, func(x SearchKey) bool { return x.Key == k.Key }) {
			out = append(out, k)
		}
	}
	return out
}

// MaskedKey is Key as shown: each of its keys masked (MaskSearchKey), so a
// list of them shows no more of any one than a single key does.
func (a SearchAPI) MaskedKey() string {
	ks := a.Keys()
	for i, k := range ks {
		ks[i] = MaskSearchKey(k)
	}
	return strings.Join(ks, ", ")
}

// MaskSearchKey is one search API key as shown: as Mask, but a Tavily
// key keeps its whole "tvly-" tag (tvly-…abcd), which says what it is
// and nothing secret of it.
func MaskSearchKey(k string) string {
	if strings.HasPrefix(k, "tvly-") && len(k) >= 16 {
		return "tvly-…" + k[len(k)-4:]
	}
	return Mask(k)
}

// Name is the vendor's name.
func (a SearchAPI) Name() string {
	if v, ok := SearchVendorOf(a.Vendor); ok {
		return v.Name
	}
	return a.Vendor
}

// Base is the address it is asked at, without a slash at its end, nor
// the vendor's own path (SearchVendor.Paths) when its URL was given with
// it: one saved so before is asked right too (#509).
func (a SearchAPI) Base() string {
	if a.URL != "" {
		return a.ownBase()
	}
	v, _ := SearchVendorOf(a.Vendor)
	return v.Base
}

// ownBase is URL without a slash at its end, nor the vendor's path at
// its end (…/search for Tavily): magpie puts that path after it.
func (a SearchAPI) ownBase() string {
	u := strings.TrimRight(a.URL, "/")
	v, _ := SearchVendorOf(a.Vendor)
	for _, p := range v.Paths {
		if len(u) > len(p) && strings.EqualFold(u[len(u)-len(p):], p) {
			return strings.TrimRight(u[:len(u)-len(p)], "/")
		}
	}
	return u
}

// Ready is whether it can be asked: a vendor magpie knows, at an address,
// with a key where it needs one (a SearXNG, You.com, may not; one that
// signs in never does: signed out, a search says so and the next API is
// asked).
func (a SearchAPI) Ready() bool {
	v, known := SearchVendorOf(a.Vendor)
	return known && a.Base() != "" && (a.Key != "" || v.KeyOptional)
}

// Problem says what keeps a saved search API from being asked (no key, no
// address), or nil.
func (a SearchAPI) Problem() error { return a.check() }

// check says what is wrong with a search API the user gives.
func (a SearchAPI) check() error {
	v, ok := SearchVendorOf(a.Vendor)
	if !ok {
		var ids []string
		for _, v := range AllSearchVendors() {
			ids = append(ids, v.ID)
		}
		return fmt.Errorf("no search API %q: one of %s", a.Vendor, strings.Join(ids, ", "))
	}
	if a.URL != "" {
		u, err := url.Parse(a.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%s: %q is not an http:// or https:// address", a.Name(), a.URL)
		}
		// the API's own paths go after it (/search), so it can't end in a
		// query or a fragment
		if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return fmt.Errorf("%s: %q has a ?query or #fragment; give its base URL alone", a.Name(), a.URL)
		}
	}
	if a.Pick != SearchPickTurns && a.Pick != SearchPickOrder {
		return fmt.Errorf("%s: pick %q is not turns or order", a.Name(), a.Pick)
	}
	if a.Vendor == "searxng" && a.URL == "" {
		return fmt.Errorf("SearXNG needs its address, as url=https://…")
	}
	if a.Key == "" && !v.KeyOptional {
		return fmt.Errorf("%s needs its API key", a.Name())
	}
	return nil
}

// SearchAPIs are the search APIs that can be asked, in the order they are
// tried: ready, and not switched off.
func SearchAPIs() []SearchAPI {
	return slices.DeleteFunc(slices.Clone(load().Searches), func(a SearchAPI) bool { return !a.Ready() || a.Off })
}

// StoredSearchAPIs are the search APIs as saved, keys and all.
func StoredSearchAPIs() []SearchAPI { return load().Searches }
