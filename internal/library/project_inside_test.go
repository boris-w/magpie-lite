package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func symlinkAt(t *testing.T, to, at string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, at); err != nil {
		t.Skip("no symlinks here:", err)
	}
}

func problemAbout(r *Result, what string) bool {
	for _, p := range r.Problems {
		if strings.HasPrefix(p.What, what) {
			return true
		}
	}
	return false
}

// A folder of the project's that is a link out of it (.claude to a folder
// anyone can read) gets no skill and no settings of the user's.
func TestProjectSkillsStayInTheProject(t *testing.T) {
	_, proj := projectLib(t)
	out := filepath.Join(t.TempDir(), "shared")
	symlinkAt(t, out, filepath.Join(proj, ".claude"))
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := ProjectSkill(proj, "pdf", []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	if !problemAbout(r, "project:pdf") {
		t.Errorf("problems: %+v", r.Problems)
	}
	if es, _ := os.ReadDir(out); len(es) != 0 {
		t.Errorf("%s has %v", out, es)
	}
}

// A project's .mcp.json that leads out of it gets none of the servers
// (and none of their keys).
func TestProjectServersStayInTheProject(t *testing.T) {
	h, proj := mcpProject(t)
	out := filepath.Join(h, "public.json")
	write(t, out, "{}\n")
	mcp := filepath.Join(proj, ".mcp.json")
	if err := os.Remove(mcp); err != nil {
		t.Fatal(err)
	}
	symlinkAt(t, out, mcp)
	r, err := ProjectServer(proj, "fs", []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Problems) == 0 {
		t.Error("no problem said")
	}
	if got := read(t, out); got != "{}\n" {
		t.Errorf("%s = %q", out, got)
	}
}
