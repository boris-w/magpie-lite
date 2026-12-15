package library

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// antigravity is a sandbox home where Antigravity's CLI is set up, its
// ~/.gemini/config the folder it keeps its customizations in.
func antigravity(t *testing.T) (home, cfg string) {
	t.Helper()
	h := sandbox(t)
	agyHere(t, h)
	return h, filepath.Join(h, ".gemini", "config")
}

// #277: Antigravity is a target, reading each from ~/.gemini/config.
func TestAntigravityTarget(t *testing.T) {
	_, cfg := antigravity(t)
	tg := targetByID("agy")
	if tg == nil {
		t.Fatalf("agy isn't a target: %v", ids(Targets()))
	}
	if tg.MCP == nil ||
		tg.MCP.Path != filepath.Join(cfg, "mcp_config.json") || tg.Skills != filepath.Join(cfg, "skills") {
		t.Errorf("target: %+v %+v", tg, tg.MCP)
	}
	for _, kind := range []string{"mcp", "skills"} {
		if id, err := Takes("antigravity-cli", kind); id != "agy" || err != nil {
			t.Errorf("%s: %q %v", kind, id, err)
		}
	}
	if ProjectSkillsDir("agy") != ".agents/skills" {
		t.Errorf("project skills: %q", ProjectSkillsDir("agy"))
	}
}

// Servers are written as agy's own `mcp add` writes them — a remote one's
// serverUrl, never url or httpUrl — into the empty file Antigravity leaves,
// keeping what the user added to an entry and their own servers.
func TestAntigravityMCP(t *testing.T) {
	_, cfg := antigravity(t)
	p := filepath.Join(cfg, "mcp_config.json")
	write(t, p, "")
	agents := []string{"agy"}
	stdio := Server{Name: "fs", Transport: "stdio", Command: "npx", Args: []string{"-y", "@mcp/fs"}, Env: map[string]string{"K": "V"}, Agents: agents}
	web := Server{Name: "web", Transport: "http", URL: "https://example.com/mcp", Headers: map[string]string{"Authorization": "Bearer x"}, Agents: agents}
	sse := Server{Name: "old", Transport: "sse", URL: "https://example.com/sse", Agents: agents}
	for _, s := range []Server{stdio, web, sse} {
		ok(t)(SaveServer("", s))
	}

	var f struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(read(t, p)), &f); err != nil {
		t.Fatalf("%v:\n%s", err, read(t, p))
	}
	w := f.MCPServers["web"]
	if w["serverUrl"] != "https://example.com/mcp" || w["url"] != nil || w["httpUrl"] != nil || w["type"] != nil {
		t.Errorf("web: %v", w)
	}
	if h, _ := w["headers"].(map[string]any); h["Authorization"] != "Bearer x" {
		t.Errorf("web headers: %v", w)
	}
	if o := f.MCPServers["old"]; o["serverUrl"] != "https://example.com/sse" || o["type"] != "sse" {
		t.Errorf("sse: %v", o)
	}
	if fs := f.MCPServers["fs"]; fs["command"] != "npx" || fs["serverUrl"] != nil {
		t.Errorf("fs: %v", fs)
	}
	got, err := targetByID("agy").MCP.read()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []Server{stdio, web, sse} {
		if s := got[want.Name]; s == nil || !s.same(&want) {
			t.Errorf("%s read back as %+v", want.Name, s)
		}
	}

	// agy's own rewrite (`agy mcp disable`) adds "disabled" and drops an
	// empty args or env; the server is still the library's, as it was
	write(t, p, `{"mcpServers": {"mine": {"url": "https://mine.example/mcp"},
		"web": {"disabled": true, "headers": {"Authorization": "Bearer x"}, "serverUrl": "https://example.com/mcp"},
		"fs": {"args": ["-y", "@mcp/fs"], "command": "npx", "env": {"K": "V"}},
		"old": {"serverUrl": "https://example.com/sse", "type": "sse"}}}`)
	before := read(t, p)
	ok(t)(Sync())
	if read(t, p) != before {
		t.Errorf("a sync rewrote servers that are as the library has them:\n%s", read(t, p))
	}
	ok(t)(SaveServer("web", Server{Name: "web", Transport: "http", URL: "https://example.com/v2", Agents: agents}))
	json.Unmarshal([]byte(read(t, p)), &f)
	if w := f.MCPServers["web"]; w["disabled"] != true || w["serverUrl"] != "https://example.com/v2" {
		t.Errorf("web after edit: %v", w)
	}

	for _, s := range []string{"fs", "web", "old"} {
		ok(t)(RemoveServer(s))
	}
	got, _ = targetByID("agy").MCP.read()
	if len(got) != 1 || got["mine"] == nil || got["mine"].URL != "https://mine.example/mcp" {
		t.Errorf("after: %+v\n%s", got, read(t, p))
	}
}

// ggbr on Discord: the Antigravity app and agy read one skills folder and
// one MCP file, ~/.gemini/config's, so they are one choice. Giving a
// skill or server to one gives it to both, switching it from one to the
// other keeps it for both, and taking it from one takes it from both; the
// file never loses the entry the other reads, not for a moment.
func TestAntigravityTwinsAreOneChoice(t *testing.T) {
	h, cfg := antigravity(t)
	write(t, filepath.Join(h, ".gemini/antigravity/agyhub_summaries_proto.pb"), "x")
	if targetByID("antigravity") == nil || targetByID("agy") == nil {
		t.Fatalf("both aren't targets: %v", ids(Targets()))
	}
	both := []string{"agy", "antigravity"}
	agentsOf := func(kind, name string) []string {
		t.Helper()
		v, err := Read(nil)
		if err != nil {
			t.Fatal(err)
		}
		if kind == "skill" {
			for _, s := range v.Skills {
				if s.Name == name {
					return slices.Sorted(slices.Values(s.Agents))
				}
			}
		} else {
			for _, s := range v.Servers {
				if s.Name == name {
					return slices.Sorted(slices.Values(s.Agents))
				}
			}
		}
		t.Fatalf("no %s %s", kind, name)
		return nil
	}
	mcp := filepath.Join(cfg, "mcp_config.json")
	inFile := func() bool {
		t.Helper()
		var f struct {
			MCPServers map[string]any `json:"mcpServers"`
		}
		if b, err := os.ReadFile(mcp); err == nil && len(b) > 0 {
			if err := json.Unmarshal(b, &f); err != nil {
				t.Fatal(err)
			}
		}
		return f.MCPServers["fs"] != nil
	}

	// the page draws them as one: each names the other
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range v.Agents {
		switch a.ID {
		case "agy", "antigravity":
			other := "agy"
			if a.ID == "agy" {
				other = "antigravity"
			}
			if !slices.Equal(a.SameSkills, []string{other}) || !slices.Equal(a.SameMCP, []string{other}) {
				t.Errorf("%s: same skills %v, same MCP %v", a.ID, a.SameSkills, a.SameMCP)
			}
		case "goose":
			// ~/.agents/skills, which other agents read too, is no twin's
			if len(a.SameSkills) > 0 {
				t.Errorf("goose has twins: %v", a.SameSkills)
			}
		}
	}

	// skills
	skill(t, filepath.Join(h, "src", "pdf"), "pdf", "PDFs")
	ok(t)(InstallSkills(filepath.Join(h, "src"), []string{"pdf"}, []string{"antigravity"}))
	if a := agentsOf("skill", "pdf"); !slices.Equal(a, both) {
		t.Errorf("given to the app: %v, want both", a)
	}
	ok(t)(SkillAgents("pdf", []string{"agy"}))
	if a := agentsOf("skill", "pdf"); !slices.Equal(a, both) {
		t.Errorf("switched to agy: %v, want both", a)
	}
	ok(t)(SkillAgents("pdf", []string{"antigravity", "claude"}))
	if a := agentsOf("skill", "pdf"); !slices.Equal(a, []string{"agy", "antigravity", "claude"}) {
		t.Errorf("one of the two named: %v, want both and claude", a)
	}
	ok(t)(EverySkillAgents([]string{"agy"}, false))
	if a := agentsOf("skill", "pdf"); !slices.Equal(a, []string{"claude"}) {
		t.Errorf("all off for agy: %v, want only claude", a)
	}
	if _, err := os.Lstat(filepath.Join(cfg, "skills", "pdf")); !os.IsNotExist(err) {
		t.Errorf("the folder both read keeps the skill: %v", err)
	}

	// MCP
	ok(t)(SaveServer("", Server{Name: "fs", Transport: "stdio", Command: "npx", Args: []string{"-y", "@mcp/fs"}, Agents: []string{"antigravity"}}))
	if a := agentsOf("server", "fs"); !slices.Equal(a, both) || !inFile() {
		t.Errorf("given to the app: %v, in the file %v", a, inFile())
	}
	ok(t)(ServerAgents("fs", []string{"agy"}))
	if a := agentsOf("server", "fs"); !slices.Equal(a, both) || !inFile() {
		t.Errorf("switched to agy: %v, in the file %v", a, inFile())
	}
	r, err := Sync()
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(r.Changed, "agy") || slices.Contains(r.Changed, "antigravity") {
		t.Errorf("a sync with nothing changed wrote %v", r.Changed)
	}
	ok(t)(EveryServerAgents([]string{"antigravity"}, false))
	if a := agentsOf("server", "fs"); len(a) != 0 || inFile() {
		t.Errorf("all off for the app: %v, in the file %v", a, inFile())
	}
	ok(t)(EveryServerAgents([]string{"agy"}, true))
	if a := agentsOf("server", "fs"); !slices.Equal(a, both) || !inFile() {
		t.Errorf("Turn all on for agy: %v, in the file %v", a, inFile())
	}

	// a list from before, ticked for one, keeps the entry for both
	func() {
		mu.Lock()
		defer mu.Unlock()
		l, err := load()
		if err != nil {
			t.Fatal(err)
		}
		l.server("fs").Agents = []string{"agy"}
		if err := l.save(); err != nil {
			t.Fatal(err)
		}
	}()
	for range 2 {
		ok(t)(Sync())
		if !inFile() {
			t.Fatal("a server ticked for agy alone left the file the app shares")
		}
	}
	r, err = Sync()
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(r.Changed, "agy") || slices.Contains(r.Changed, "antigravity") {
		t.Errorf("one ticked for agy alone is written again on each sync: %v", r.Changed)
	}

	// a project's too
	proj := filepath.Join(h, "proj")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	ok(t)(AddProject(proj))
	ok(t)(ProjectSkill(proj, "pdf", []string{"antigravity"}))
	ok(t)(ProjectServer(proj, "fs", []string{"agy"}))
	func() {
		mu.Lock()
		defer mu.Unlock()
		l, err := load()
		if err != nil {
			t.Fatal(err)
		}
		p := l.project(proj)
		if a := slices.Sorted(slices.Values(p.Skills["pdf"])); !slices.Equal(a, both) {
			t.Errorf("project skill: %v", a)
		}
		if a := slices.Sorted(slices.Values(p.Servers["fs"])); !slices.Equal(a, both) {
			t.Errorf("project server: %v", a)
		}
	}()
}

// With the app alone here, agy is no twin of it: a skill given to the app
// is the app's alone, as before.
func TestAntigravityAloneHasNoTwin(t *testing.T) {
	h := sandbox(t)
	write(t, filepath.Join(h, ".gemini/antigravity/agyhub_summaries_proto.pb"), "x")
	if targetByID("agy") != nil {
		t.Skip("agy is found here")
	}
	skill(t, filepath.Join(h, "src", "pdf"), "pdf", "PDFs")
	ok(t)(InstallSkills(filepath.Join(h, "src"), []string{"pdf"}, []string{"antigravity"}))
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range v.Skills {
		if s.Name == "pdf" && !slices.Equal(s.Agents, []string{"antigravity"}) {
			t.Errorf("agents: %v", s.Agents)
		}
	}
	for _, a := range v.Agents {
		if a.ID == "antigravity" && (len(a.SameSkills) > 0 || len(a.SameMCP) > 0) {
			t.Errorf("twins with the app alone: %v %v", a.SameSkills, a.SameMCP)
		}
	}
}

// With the MCP router on, the app and agy share one router entry in the
// file they both read: written once, not over again by each on every
// sync, and backed up each time.
func TestAntigravityTwinsShareOneRouterEntry(t *testing.T) {
	h, cfg := antigravity(t)
	write(t, filepath.Join(h, ".gemini/antigravity/agyhub_summaries_proto.pb"), "x")
	t.Cleanup(hubStopAll)
	ok(t)(SaveServer("", Server{Name: "fs", Transport: "stdio", Command: "npx", Args: []string{"-y", "@mcp/fs"}, Agents: []string{"antigravity"}}))
	ok(t)(SetMCPHub(true))
	p := filepath.Join(cfg, "mcp_config.json")
	if !strings.Contains(read(t, p), `"`+HubEntry+`"`) {
		t.Fatalf("no router entry:\n%s", read(t, p))
	}
	for i := range 2 {
		r, err := Sync()
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(r.Changed, "agy") || slices.Contains(r.Changed, "antigravity") {
			t.Errorf("sync %d wrote the shared file again: %v\n%s", i, r.Changed, read(t, p))
		}
	}
}
