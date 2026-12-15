package library

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// cavemanRepo serves a repository of three skills, as GitHub's tarball.
func cavemanRepo(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(tarball(t, map[string]string{
			"skills/caveman/SKILL.md":        "---\nname: caveman\ndescription: Talk like caveman\n---\n",
			"skills/caveman-commit/SKILL.md": "---\nname: caveman-commit\ndescription: Commit like caveman\n---\n",
			"skills/caveman-review/SKILL.md": "---\nname: caveman-review\ndescription: Review like caveman\n---\n",
		}))
	}))
	t.Cleanup(srv.Close)
	old := tarballURL
	tarballURL = func(repo, ref string) string { return srv.URL + "/" + repo + "/" + ref }
	t.Cleanup(func() { tarballURL = old })
}

// An install that copied a skill and then stopped before the library was
// saved left its folder unlisted, in the way of every later try. A folder
// holding exactly the skill's files is listed where it is; nothing in it
// is written.
func TestInstallListsItsOwnLeftoverFolder(t *testing.T) {
	sandbox(t)
	cavemanRepo(t)
	p, err := ProbeSkills("owner/caveman")
	if err != nil {
		t.Fatal(err)
	}
	if err := copyDir(filepath.Join(p.root, "skills", "caveman-commit"), skillDir("caveman-commit")); err != nil {
		t.Fatal(err)
	}
	r := ok(t)(InstallSkills("owner/caveman", []string{"skills/caveman-commit", "skills/caveman-review"}, []string{"claude"}))
	if !slices.Equal(r.Installed, []string{"caveman-review"}) || !slices.Equal(r.Had, []string{"caveman-commit"}) || len(r.Skipped) != 0 {
		t.Errorf("installed %v had %v skipped %+v", r.Installed, r.Had, r.Skipped)
	}
	l, _ := load()
	s := l.skill("caveman-commit")
	if s == nil || s.Source == nil || s.Source.Repo != "owner/caveman" || s.Source.Path != "skills/caveman-commit" || s.Hash == "" {
		t.Fatalf("caveman-commit: %+v", s)
	}
	if !ours(filepath.Join(os.Getenv("HOME"), ".claude/skills/caveman-commit"), "caveman-commit") {
		t.Error("claude wasn't given caveman-commit")
	}
}

// A skill by that name the library lists from somewhere else is another
// skill: it stays as it is, and the repository's goes in beside it by a
// name of its own (mora1n on Discord).
func TestInstallSetPutsAnotherByTheSameNameBeside(t *testing.T) {
	h := sandbox(t)
	cavemanRepo(t)
	src := filepath.Join(h, "src")
	skill(t, filepath.Join(src, "caveman"), "caveman", "Another caveman")
	ok(t)(InstallSkills(src, []string{"caveman"}, []string{"claude"}))

	r := ok(t)(InstallSkills("owner/caveman", []string{"skills/caveman", "skills/caveman-review"}, []string{"claude"}))
	if !slices.Equal(r.Installed, []string{"caveman-owner", "caveman-review"}) || len(r.Skipped) != 0 {
		t.Errorf("installed %v skipped %+v", r.Installed, r.Skipped)
	}
	l, _ := load()
	if s := l.skill("caveman"); s == nil || s.Source == nil || s.Source.Kind != "folder" {
		t.Errorf("caveman is now %+v", s)
	}
	if got := read(t, filepath.Join(skillDir("caveman"), "SKILL.md")); !strings.Contains(got, "Another caveman") {
		t.Errorf("caveman's SKILL.md is now %q", got)
	}
	if got := read(t, filepath.Join(skillDir("caveman-owner"), "SKILL.md")); !strings.HasPrefix(got, "---\nname: caveman-owner\n") || !strings.Contains(got, "Talk like caveman") {
		t.Errorf("caveman-owner's SKILL.md is %q", got)
	}
	for _, n := range []string{"caveman", "caveman-owner"} {
		if !ours(filepath.Join(h, ".claude/skills", n), n) {
			t.Errorf("claude wasn't given %s", n)
		}
	}
}
