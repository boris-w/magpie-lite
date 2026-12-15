package gateway

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
)

// An MCP gateway's key (ifitscolorful on X), held to no model, uses the
// hub from another computer as a full key does: the Library's servers
// that run as programs here are given to it, which a key held to some
// models isn't (nativeHeld), since no model limit is there for a program
// to slip past; its MCP list is what holds it to servers. Its chat is
// refused. A key held to no MCP server is refused the hub.
func TestMCPOnlyKeyUsesTheHub(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	t.Setenv("MAGPIE_PUBLIC_URL", "")
	t.Setenv("MAGPIE_TRUST_PROXY", "")
	servers := []HubServer{{Name: "shell", Program: true}, {Name: "docs"}}
	var tools []HubTool
	for _, s := range servers {
		tools = append(tools, HubTool{Server: s.Name, Tool: "do", Spec: hubSpec("do")})
	}
	f := &fakeHub{on: true, tools: map[string][]HubTool{"": tools}, servers: map[string][]HubServer{"": servers}}
	withHub(t, f)
	h := lanGuard(New().Handler())
	keys, secrets := newCaller(t, "MCP gateway", "Narrow", "Models only")
	if _, err := access.Update("models-key", access.Change{Key: keys[0].ID, Models: []string{access.NoModels}}); err != nil {
		t.Fatal(err)
	}
	if _, err := access.Update("models-key", access.Change{Key: keys[1].ID, Models: []string{"some/model"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := access.Update("mcp-key", access.Change{Key: keys[2].ID, MCP: []string{access.NoMCP}}); err != nil {
		t.Fatal(err)
	}
	const there = "192.0.2.7:4000"
	auth := func(i int) []string { return []string{"Authorization", "Bearer " + secrets[i]} }
	listed := func(i int) []string {
		return listedNames(t, readMCP(t, hubPostAt(h, HubMCPAll, there, toolsList, auth(i)...)))
	}
	if got := listed(0); !slices.Contains(got, "shell"+hubSep+"do") || !slices.Contains(got, "docs"+hubSep+"do") {
		t.Errorf("the MCP-only key is given %v", got)
	}
	if got := listed(1); slices.Contains(got, "shell"+hubSep+"do") || !slices.Contains(got, "docs"+hubSep+"do") {
		t.Errorf("a key held to some models is given %v", got)
	}
	if w := hubPostAt(h, HubMCPAll, there, toolsList, auth(2)...); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), KeyNoMCPCode) {
		t.Errorf("the models-only key on the hub: %d %.200s", w.Code, w.Body)
	}
	r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(chatReq))
	r.RemoteAddr, r.Host = there, "127.0.0.1:3425"
	r.Header.Set("Authorization", "Bearer "+secrets[0])
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), KeyNoModelsCode) || !strings.Contains(w.Body.String(), "MCP servers only") {
		t.Errorf("the MCP-only key's chat: %d %.300s", w.Code, w.Body)
	}
}
