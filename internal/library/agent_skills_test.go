package library

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A skill given to Kimi Code is one link in ~/.agents/skills, which Goose
// shares; Gemini CLI, which reads that folder as well, gets no second link
// in its own, and gets one again once it's not there. Codex keeps its own
// link to the library's folder: ChatGPT's Work reads its folder alone.
func TestSharedSkillsWrittenOnce(t *testing.T) {
	h := sandbox(t)
	write(t, filepath.Join(h, ".kimi/config.toml"), "")
	src := filepath.Join(h, "src/skills")
	skill(t, filepath.Join(src, "pdf"), "pdf", "Read PDFs")
	shared := filepath.Join(h, ".agents/skills/pdf")
	cx, cl := filepath.Join(h, ".codex/skills/pdf"), filepath.Join(h, ".claude/skills/pdf")

	ok(t)(InstallSkills(src, []string{"pdf"}, []string{"claude", "codex", "kimi"}))
	if !ours(shared, "pdf") {
		t.Error("~/.agents/skills/pdf isn't the library's")
	}
	if !ours(cl, "pdf") {
		t.Error("claude hasn't it")
	}
	if !ours(cx, "pdf") || realDir(cx) != realDir(shared) {
		t.Error("codex hasn't its own link to the library's")
	}
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	also := map[string][]string{}
	for _, a := range v.Agents {
		also[a.ID] = a.SkillsAlso
	}
	for id, w := range map[string]string{"codex": "kimi", "gemini": "goose", "kimi": "goose", "goose": "kimi"} {
		if !slices.Contains(also[id], w) {
			t.Errorf("%s reads %s's skills too: %v", id, w, also[id])
		}
	}
	if slices.Contains(also["claude"], "kimi") {
		t.Errorf("claude reads no ~/.agents/skills: %v", also["claude"])
	}

	// Kimi Code (and Goose) off: Codex gets its own again, the shared goes
	ok(t)(SkillAgents("pdf", []string{"claude", "codex"}))
	if !ours(cx, "pdf") {
		t.Error("codex hasn't it")
	}
	if _, err := os.Lstat(shared); !os.IsNotExist(err) {
		t.Error("~/.agents/skills still has it")
	}
	// on again: once in ~/.agents/skills, and codex's own stays
	ok(t)(SkillAgents("pdf", []string{"claude", "codex", "goose"}))
	if !ours(cx, "pdf") || !ours(shared, "pdf") {
		t.Error("not once in ~/.agents/skills, beside codex's own")
	}
	if _, err := os.Stat(filepath.Join(src, "pdf/SKILL.md")); err != nil {
		t.Error("the user's folder went")
	}
}

// A skill of the user's own in ~/.agents/skills brought into the library
// stays there as it is, and Kimi Code, whose folder it is, has it without
// a word of its "own skill by that name".
func TestImportSharedSkillForKimi(t *testing.T) {
	h := sandbox(t)
	// goose off: its folder and, since the sandbox puts the agents' CLIs
	// beside them (#2177), its CLI too
	os.RemoveAll(filepath.Join(h, ".config/goose"))
	os.Remove(filepath.Join(h, "bin/goose"))
	os.Remove(filepath.Join(h, "bin/goose.exe"))
	write(t, filepath.Join(h, ".kimi/config.toml"), "")
	shared := filepath.Join(h, ".agents/skills/orca")
	skill(t, shared, "orca", "Orca")
	ok(t)(ImportSkill("orca"))
	if fi, err := os.Lstat(shared); err != nil || !fi.IsDir() {
		t.Errorf("the shared folder's skill: %v", err)
	}
	v, _ := Read(nil)
	if len(v.Skills) != 1 || !slices.Equal(v.Skills[0].Agents, []string{"kimi"}) || len(v.Skills[0].Problems) != 0 {
		t.Errorf("skills: %+v", v.Skills)
	}
	ok(t)(Sync())
}

// A skill kept in ~/.agents/skills reaches ZCode, which reads that folder
// beside its own ~/.zcode/skills: giving it to zcode ticks the chip the
// shared copy already answers, and no second link lands in its own folder
// (#4987).
func TestSharedSkillReachesZCode(t *testing.T) {
	h := sandbox(t)
	write(t, filepath.Join(h, ".zcode/cli/config.json"), "")
	write(t, filepath.Join(h, ".zcode/v2/config.json"), "{}")
	shared := filepath.Join(h, ".agents/skills/orca")
	skill(t, shared, "orca", "Orca")
	ok(t)(ImportSkill("orca"))
	own := filepath.Join(h, ".zcode/skills/orca")

	ok(t)(SkillAgents("orca", []string{"kimi", "zcode"}))
	if _, err := os.Lstat(own); !os.IsNotExist(err) {
		t.Error("zcode has a second link to it in its own folder")
	}
	ok(t)(Sync())
	if _, err := os.Lstat(own); !os.IsNotExist(err) {
		t.Error("zcode's own folder got it on the sync too")
	}
}

// Mistral Vibe reads $VIBE_HOME/AGENTS.md and $VIBE_HOME/skills/<name>, else
// the same under ~/.vibe (alterxyz4 on X).
// Bub reads the shared ~/.agents/skills, and its MCP servers from the
// bub-mcp plugin's mcp.json in $BUB_HOME (else ~/.bub), in mcpServers
// form; it has no user-wide instructions file.
func TestBubTarget(t *testing.T) {
	h := sandbox(t)
	t.Setenv("BUB_HOME", "")
	write(t, filepath.Join(h, ".bub", "config.yml"), "")
	tg := targetByID("bub")
	if tg == nil || tg.Skills != filepath.Join(h, ".agents", "skills") || tg.MCP == nil || tg.MCP.Path != filepath.Join(h, ".bub", "mcp.json") || tg.MCP.Format != fmtKimi {
		t.Fatalf("bub: %+v", tg)
	}
	v := filepath.Join(h, "bhome")
	t.Setenv("BUB_HOME", v)
	write(t, filepath.Join(v, "config.yml"), "")
	if tg := targetByID("bub"); tg == nil || tg.MCP == nil || tg.MCP.Path != filepath.Join(v, "mcp.json") {
		t.Fatalf("bub under BUB_HOME: %+v", tg)
	}
}

func TestVibeTarget(t *testing.T) {
	h := sandbox(t)
	t.Setenv("VIBE_HOME", "")
	write(t, filepath.Join(h, ".vibe", "config.toml"), "")
	tg := targetByID("vibe")
	if tg == nil || tg.Skills != filepath.Join(h, ".vibe", "skills") {
		t.Fatalf("vibe: %+v", tg)
	}
	v := filepath.Join(h, "vhome")
	t.Setenv("VIBE_HOME", v)
	write(t, filepath.Join(v, "config.toml"), "")
	if tg := targetByID("vibe"); tg == nil || tg.Skills != filepath.Join(v, "skills") {
		t.Fatalf("vibe under VIBE_HOME: %+v", tg)
	}
}
