package library

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The library keeps $HOME/bin/x as written; Claude Code's file has
// ${HOME}/bin/x (${USERPROFILE}/bin/x on Windows), Codex's this home's
// path, and a second sync rewrites neither.
func TestCmdVarsSync(t *testing.T) {
	h := sandbox(t)
	s := Server{Name: "mine", Transport: "stdio", Command: "$HOME/bin/x", Args: []string{"~/notes"},
		Agents: []string{"claude", "codex"}}
	if r, err := SaveServer("", s); err != nil || len(r.Problems) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if got := l.server("mine"); got == nil || got.Command != "$HOME/bin/x" || !slices.Equal(got.Args, []string{"~/notes"}) {
		t.Errorf("the library has %+v", got)
	}
	claude := read(t, filepath.Join(h, ".claude.json"))
	hv := `"${HOME}/bin/x"`
	if runtime.GOOS == "windows" {
		hv = `"${USERPROFILE}/bin/x"`
	}
	if !strings.Contains(claude, hv) || !strings.Contains(claude, filepath.ToSlash(h)+`/notes"`) && !strings.Contains(claude, strings.ReplaceAll(h, `\`, `\\`)+`/notes"`) {
		t.Errorf("claude:\n%s", claude)
	}
	codex := read(t, filepath.Join(h, ".codex/config.toml"))
	if strings.Contains(codex, "$HOME") || strings.Contains(codex, "~/") || !strings.Contains(codex, "/bin/x") {
		t.Errorf("codex:\n%s", codex)
	}
	if r, err := Sync(); err != nil || len(r.Changed) != 0 {
		t.Errorf("sync: %+v %v", r, err)
	}
	if after := read(t, filepath.Join(h, ".claude.json")) + read(t, filepath.Join(h, ".codex/config.toml")); after != claude+codex {
		t.Errorf("a sync rewrote them:\n%s", after)
	}
}

// magpie starts a command with its ~ and variables put in: the check (and
// so the MCP router, which starts it the same way) and Codex on magpie.
func TestCmdVarsLaunch(t *testing.T) {
	fake := fakeStdio(t, "ok", nil)
	dir, base := filepath.Dir(fake.Command), filepath.Base(fake.Command)
	t.Setenv("MAGPIE_T_DIR", dir)
	byVar := *fake
	byVar.Command = "$MAGPIE_T_DIR/" + base
	if h := CheckServer(context.Background(), &byVar); h.State != "ok" || h.Tools != 3 {
		t.Errorf("$MAGPIE_T_DIR: %+v", h)
	}
	// a home of the test's own (the fake refuses one outside it), with the
	// server in it
	h := t.TempDir()
	b, err := os.ReadFile(fake.Command)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h, base), b, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	byHome := *fake
	byHome.Command = "~/" + base
	if h := CheckServer(context.Background(), &byHome); h.State != "ok" || h.Tools != 3 {
		t.Errorf("~: %+v", h)
	}
	spec, ok := specOf(&Server{Transport: "stdio", Command: "${HOME}/bin/x", Args: []string{"~/a", "$MAGPIE_T_DIR"}})
	if want := []string{h + "/a", dir}; !ok || spec.Command != h+"/bin/x" || !slices.Equal(spec.Args, want) {
		t.Errorf("spec: %+v", spec)
	}
}

// The reporter's server: %USERPROFILE% then the program, started by the
// check (and so the router) on this system.
func TestCmdVarsUserProfileLaunch(t *testing.T) {
	fake := fakeStdio(t, "ok", nil)
	base := filepath.Base(fake.Command)
	h := t.TempDir()
	b, err := os.ReadFile(fake.Command)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h, base), b, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	for _, c := range []string{"%USERPROFILE%" + string(filepath.Separator) + base, "%HOME%/" + base, "$USERPROFILE/" + base} {
		s := *fake
		s.Command = c
		if got := CheckServer(context.Background(), &s); got.State != "ok" || got.Tools != 3 {
			t.Errorf("%s: %+v", c, got)
		}
	}
}
