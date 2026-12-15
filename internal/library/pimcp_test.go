package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/tidwall/jsonc"
)

func piDoc(t *testing.T, p string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(jsonc.ToJSON([]byte(read(t, p))), &doc); err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return doc
}

func piServers(t *testing.T, p string) map[string]map[string]any {
	t.Helper()
	var doc struct{ MCPServers map[string]map[string]any }
	if err := json.Unmarshal(jsonc.ToJSON([]byte(read(t, p))), &doc); err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return doc.MCPServers
}

// With pi-mcp-extension too, both files get the servers, each keeping the
// user's fields, and the extension's mcp.json is left where it is.
func TestPiMCPBoth(t *testing.T) {
	h := sandbox(t)
	d := filepath.Join(h, ".pi/agent")
	write(t, filepath.Join(d, "settings.json"), `{"packages": ["npm:pi-mcp-extension", "npm:pi-mcp-adapter"]}`)
	write(t, filepath.Join(d, "npm/node_modules/pi-mcp-adapter/package.json"), `{"name": "pi-mcp-adapter", "version": "3.1.0"}`)
	old, adapter := filepath.Join(d, "mcp.json"), filepath.Join(d, "mcp-adapter.json")
	write(t, old, `{"mcpServers": {"ev": {"transport": "sse", "url": "https://example.com/old", "lifecycle": "eager"}, "theirs": {"command": "t"}}}`)
	tg := targetByID("pi")
	if tg.MCP.Path != adapter || len(tg.MCP.Also) != 1 || tg.MCP.Also[0] != old {
		t.Fatalf("target: %+v", tg.MCP)
	}
	if have, _ := tg.MCP.read(); have["theirs"] == nil {
		t.Errorf("mcp.json's own server not found: %v", have)
	}
	ok(t)(SaveServer("", Server{Name: "ev", Transport: "sse", URL: "https://example.com/sse", Agents: []string{"pi"}}))
	for _, p := range []string{old, adapter} {
		ev := piServers(t, p)["ev"]
		if ev["url"] != "https://example.com/sse" || ev["transport"] != "sse" || ev["httpTransport"] != "sse" {
			t.Errorf("%s: %v", p, ev)
		}
	}
	if piServers(t, old)["ev"]["lifecycle"] != "eager" || piServers(t, old)["theirs"] == nil {
		t.Errorf("mcp.json: %v", piServers(t, old))
	}
	// a file of the two missing the server is written again
	write(t, old, `{"mcpServers": {}}`)
	ok(t)(Sync())
	if piServers(t, old)["ev"] == nil {
		t.Error("mcp.json not written again")
	}
	ok(t)(RemoveServer("ev"))
	if piServers(t, old)["ev"] != nil || piServers(t, adapter)["ev"] != nil {
		t.Error("ev left behind")
	}
}

// pi-mcp-extension alone reads its home's ~/.pi/agent/mcp.json, whatever
// PI_CODING_AGENT_DIR says; with nothing installed and Pi's version not
// known, Pi's own mcp.json: only Pi's own MCP could read a server then.
func TestPiMCPExtension(t *testing.T) {
	h := sandbox(t)
	if tg := targetByID("pi"); tg.MCP.Path != filepath.Join(h, ".pi/agent/mcp.json") || tg.MCP.Format != fmtPiNative {
		t.Errorf("nothing installed: %+v", tg.MCP)
	}
	d := filepath.Join(h, "pi-dir")
	t.Setenv("PI_CODING_AGENT_DIR", d)
	write(t, filepath.Join(d, "settings.json"), `{"packages": ["npm:pi-mcp-extension"]}`)
	if tg := targetByID("pi"); tg.MCP.Path != filepath.Join(h, ".pi/agent/mcp.json") {
		t.Errorf("extension: %s", tg.MCP.Path)
	}
}

// The installed MCP extension configuration determines which file Pi reads.
func TestPiMCPNative(t *testing.T) {
	h := sandbox(t)
	d := filepath.Join(h, ".pi/agent")
	native, adapter := filepath.Join(d, "mcp.json"), filepath.Join(d, "mcp-adapter.json")
	write(t, filepath.Join(d, "settings.json"), `{"extensions":["-builtin:mcp"]}`)
	tg := targetByID("pi")
	if tg.MCP.Path != adapter || tg.MCP.Format != fmtPi || tg.MCPVia != "pi-mcp-adapter" {
		t.Fatalf("native off: %+v via %q", tg.MCP, tg.MCPVia)
	}
	ok(t)(SaveServer("", Server{Name: "docs", Transport: "http", URL: "https://example.com/mcp",
		Headers: map[string]string{"Authorization": "Bearer ${DOCS_TOKEN}"}, Agents: []string{"pi"}}))
	ok(t)(SaveServer("", Server{Name: "fs", Transport: "stdio", Command: "npx", Args: []string{"-y", "fs"}, Agents: []string{"pi"}}))
	if s := piServers(t, adapter); s["docs"]["httpTransport"] != "streamable-http" || s["fs"]["command"] != "npx" {
		t.Fatalf("mcp-adapter.json: %v", s)
	}
	// the user's own, and a field of theirs on magpie's; the adapter's settings
	edit := piDoc(t, adapter)
	servers := edit["mcpServers"].(map[string]any)
	servers["theirs"] = map[string]any{"command": "t", "lifecycle": "eager"}
	servers["fs"].(map[string]any)["idleTimeout"] = 5
	edit["settings"] = map[string]any{"toolPrefix": "short"}
	b, _ := json.Marshal(edit)
	write(t, adapter, string(b))
	// and one already in mcp.json, differently: it stays as it is
	write(t, native, `{"autoEnableCodemode": false, "mcpServers": {"theirs": {"command": "mine"}}}`)

	backups := func() int {
		bs, _ := filepath.Glob(filepath.Join(BackupDir(), "*", "pi", "mcp-adapter.json"))
		return len(bs)
	}
	before := backups()

	// native enabled: Pi's own mcp.json
	write(t, filepath.Join(d, "settings.json"), `{}`)
	tg = targetByID("pi")
	if tg.MCP.Path != native || tg.MCP.Format != fmtPiNative || tg.MCPVia != "" {
		t.Fatalf("native enabled: %+v via %q", tg.MCP, tg.MCPVia)
	}
	got := piServers(t, native)
	if got["docs"]["url"] != "https://example.com/mcp" || got["fs"]["command"] != "npx" || got["fs"]["idleTimeout"] != 5.0 {
		t.Errorf("not moved: %v", got)
	}
	if got["theirs"]["command"] != "mine" || piDoc(t, native)["autoEnableCodemode"] != false {
		t.Errorf("mcp.json's own changed: %s", read(t, native))
	}
	// what differs, and the adapter's settings, stay; still found
	left := piDoc(t, adapter)
	if s := piServers(t, adapter); len(s) != 1 || s["theirs"]["command"] != "t" || left["settings"] == nil {
		t.Errorf("left in mcp-adapter.json: %s", read(t, adapter))
	}
	if len(tg.MCP.Extra) != 1 || tg.MCP.Extra[0] != adapter {
		t.Errorf("extra: %v", tg.MCP.Extra)
	}
	if n := backups(); n != before+1 {
		t.Errorf("backups of mcp-adapter.json: %d, %d before", n, before)
	}
	have, err := tg.MCP.read()
	if err != nil || have["docs"] == nil || have["docs"].Transport != "http" || have["theirs"].Command != "mine" {
		t.Errorf("read: %v %v", have, err)
	}

	// written again, in Pi's shape: no adapter keys, the user's kept
	ok(t)(Sync())
	ok(t)(SaveServer("docs", Server{Name: "docs", Transport: "http", URL: "https://example.com/v2/mcp", Agents: []string{"pi"}}))
	ok(t)(SaveServer("fs", Server{Name: "fs", Transport: "stdio", Command: "uvx", Env: map[string]string{"K": "${K}"}, Agents: []string{"pi"}}))
	got = piServers(t, native)
	docs, fs := got["docs"], got["fs"]
	if docs["url"] != "https://example.com/v2/mcp" || docs["httpTransport"] != nil || docs["transport"] != nil || docs["type"] != nil {
		t.Errorf("docs: %v", docs)
	}
	if fs["command"] != "uvx" || fs["env"].(map[string]any)["K"] != "${K}" || fs["idleTimeout"] != 5.0 {
		t.Errorf("fs: %v", fs)
	}
	if piServers(t, adapter)["docs"] != nil {
		t.Error("docs written to mcp-adapter.json")
	}
	// SSE is refused: Pi's own has none
	if err := tg.MCP.supports(&Server{Transport: "sse"}); err != errNoSSE {
		t.Errorf("sse: %v", err)
	}
	ok(t)(RemoveServer("fs"))
	if piServers(t, native)["fs"] != nil {
		t.Error("fs left behind")
	}

	// pi-mcp-adapter still installed stands in for Pi's own: its file
	write(t, filepath.Join(d, "settings.json"), `{"packages": ["npm:pi-mcp-adapter"]}`)
	if tg := targetByID("pi"); tg.MCP.Path != adapter || tg.MCPVia != "pi-mcp-adapter" {
		t.Errorf("0.99 with the adapter: %+v via %q", tg.MCP, tg.MCPVia)
	}
	// and in Pi's extensions folder, unlisted
	write(t, filepath.Join(d, "settings.json"), `{}`)
	write(t, filepath.Join(d, "extensions/pi-mcp-adapter/package.json"), `{"name": "pi-mcp-adapter", "version": "3.1.0"}`)
	if tg := targetByID("pi"); tg.MCP.Path != adapter {
		t.Errorf("0.99 with the adapter in extensions: %s", tg.MCP.Path)
	}
	os.RemoveAll(filepath.Join(d, "extensions"))
	// Pi's own turned off
	write(t, filepath.Join(d, "settings.json"), `{"extensions": ["-builtin:mcp"]}`)
	if tg := targetByID("pi"); tg.MCP.Format == fmtPiNative {
		t.Errorf("-builtin:mcp: %+v", tg.MCP)
	}
	write(t, filepath.Join(d, "settings.json"), `{}`)
	if tg := targetByID("pi"); tg.MCP.Path != native || tg.MCP.Format != fmtPiNative {
		t.Errorf("native default: %+v", tg.MCP)
	}
}

// #1097: when pi-mcp-adapter 4 is loaded and mcp.json is moved whole to
// mcp-adapter.json, the user's mcp.json is copied aside first, byte for
// byte, and its servers survive.
func TestPiMCPWholeMoveKeepsABackup(t *testing.T) {
	h := sandbox(t)
	d := filepath.Join(h, ".pi/agent")
	write(t, filepath.Join(d, "settings.json"), `{ "quietStartup": false, "packages": ["npm:pi-mcp-adapter"] }`)
	write(t, filepath.Join(d, "npm/node_modules/pi-mcp-adapter/package.json"), `{"name": "pi-mcp-adapter", "version": "4.0.0"}`)
	old, adapter := filepath.Join(d, "mcp.json"), filepath.Join(d, "mcp-adapter.json")
	mine := `{ "mcpServers": { "demo": { "url": "https://mcp.exa.ai/mcp" } } }
`
	write(t, old, mine)
	targetByID("pi")
	bs, _ := filepath.Glob(filepath.Join(BackupDir(), "*", "pi", "mcp.json"))
	if len(bs) != 1 {
		t.Fatalf("backups of mcp.json: %v", bs)
	}
	if got := read(t, bs[0]); got != mine {
		t.Errorf("backup: %q, want the user's %q", got, mine)
	}
	if exists(old) {
		if piServers(t, old)["demo"] == nil {
			t.Errorf("mcp.json lost demo: %s", read(t, old))
		}
	} else if piServers(t, adapter)["demo"] == nil {
		t.Errorf("demo neither in mcp.json nor in mcp-adapter.json: %s", read(t, adapter))
	}
}
