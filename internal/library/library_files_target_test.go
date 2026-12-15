package library

import (
	"os"
	"path/filepath"
	"testing"
)

// TomXPRIME (#7994, Windows, v0.1.4947): with no Codex CLI, Codex app or
// Cindy here, only the ~/.codex/auth.json a ChatGPT sign-in in magpie
// wrote, the Library listed Codex (instructions, skills, MCP) and linked
// skills into ~/.codex/skills, while the Agents page and `magpie ls` rightly
// left Codex out. Claude Code's ~/.claude with the .credentials.json its
// sign-in writes off the Mac was the same.
func TestSignInFolderIsNoLibraryTarget(t *testing.T) {
	for _, tc := range []struct{ id, dir, file string }{
		{"codex", ".codex", "auth.json"},
		{"claude", ".claude", ".credentials.json"},
	} {
		h := sandbox(t)
		os.Remove(filepath.Join(h, "bin", tc.id))
		os.Remove(filepath.Join(h, "bin", tc.id+".exe"))
		os.RemoveAll(filepath.Join(h, tc.dir))
		write(t, filepath.Join(h, tc.dir, tc.file), `{"tokens":{}}`)
		write(t, filepath.Join(h, tc.dir, "skills", "learned", "SKILL.md"), "x")
		if tg := targetByID(tc.id); tg != nil {
			t.Errorf("%s: a target for ~/%s holding only its sign-in and skills: %v", tc.id, tc.dir, ids(Targets()))
		}
		ok(t)(CreateSkill("my-skill", "x", []string{"claude", "codex", "opencode"}))
		if _, err := os.Lstat(filepath.Join(h, tc.dir, "skills", "my-skill")); err == nil {
			t.Errorf("%s: a skill linked into ~/%s/skills", tc.id, tc.dir)
		}
	}
}
