package library

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/mcpauth/mcpauthtest"
)

// desktopOnMagpie puts the sandbox's Claude Desktop on magpie's gateway as
// agent.desktopOn leaves it: _meta.json applying magpie's profile, the
// profile holding what's given (prof). It returns the profile's path.
func desktopOnMagpie(t *testing.T, h, prof string) string {
	t.Helper()
	p, p3 := desktopFiles(t, h)
	write(t, p, `{"deploymentMode": "3p"}`)
	write(t, p3, `{"deploymentMode": "3p"}`)
	const id = "00000000-0000-4000-8000-6d6167706965"
	lib := filepath.Join(filepath.Dir(p3), "configLibrary")
	write(t, filepath.Join(lib, "_meta.json"), `{"appliedId": "`+id+`", "entries": [{"id": "`+id+`", "name": "magpie"}]}`)
	pf := filepath.Join(lib, id+".json")
	write(t, pf, prof)
	return pf
}

// managedOf is the profile's managedMcpServers, in order.
func managedOf(t *testing.T, pf string) []map[string]any {
	t.Helper()
	var doc struct {
		Managed []map[string]any `json:"managedMcpServers"`
	}
	if err := json.Unmarshal([]byte(read(t, pf)), &doc); err != nil {
		t.Fatalf("%s: %v", pf, err)
	}
	return doc.Managed
}

// The list magpie made is taken out with magpie's last entry, and an
// entry magpie wrote keeps what the user added to it since.
func TestClaudeDesktopManagedOwnList(t *testing.T) {
	h := sandbox(t)
	pf := desktopOnMagpie(t, h, `{"inferenceProvider": "gateway"}`)
	ok(t)(SaveServer("", Server{Name: "web", Transport: "sse", URL: "https://example.com/sse", Agents: []string{"claude-desktop"}}))
	m := managedOf(t, pf)
	if len(m) != 1 || m[0]["transport"] != "sse" {
		t.Fatalf("managedMcpServers: %v", m)
	}
	// the user sets a tool policy on it in Desktop
	write(t, pf, `{"inferenceProvider": "gateway", "managedMcpServers": [{"name": "web", "transport": "sse", "url": "https://example.com/sse", "toolPolicy": {"*": "ask"}}]}`)
	ok(t)(SaveServer("web", Server{Name: "web", Transport: "http", URL: "https://example.com/mcp", Agents: []string{"claude-desktop"}}))
	if m := managedOf(t, pf); len(m) != 1 || m[0]["url"] != "https://example.com/mcp" || m[0]["toolPolicy"] == nil {
		t.Fatalf("after the url changed: %v", m)
	}
	ok(t)(SaveServer("web", Server{Name: "web", Transport: "http", URL: "https://example.com/mcp", Agents: []string{}}))
	if s := read(t, pf); strings.Contains(s, "managedMcpServers") || !strings.Contains(s, `"inferenceProvider"`) {
		t.Errorf("profile: %s", s)
	}
}

// A server magpie is signed in to reaches Desktop through the gateway on
// this computer, as it reaches every other agent: its address, with no
// token of the server's in the entry.
func TestClaudeDesktopManagedSignedIn(t *testing.T) {
	h := sandbox(t)
	pf := desktopOnMagpie(t, h, `{"inferenceProvider": "gateway"}`)
	f := mcpauthtest.New(t)
	ok(t)(SaveServer("", Server{Name: "signed", Transport: "http", URL: f.URL, Headers: map[string]string{"Authorization": "Bearer old", "X-Team": "a"}, Agents: []string{"claude-desktop"}}))
	f.SignIn(t, "signed")
	ok(t)(Sync())
	m := managedOf(t, pf)
	if len(m) != 1 || m[0]["url"] != strings.TrimRight(gateway.URL(), "/")+"/mcp/signed" {
		t.Fatalf("managedMcpServers: %v", m)
	}
	hd, _ := m[0]["headers"].(map[string]any)
	if hd["Authorization"] != nil || hd["X-Team"] != "a" {
		t.Errorf("headers: %v", hd)
	}
}
