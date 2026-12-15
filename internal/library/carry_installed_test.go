package library

import (
	"path/filepath"
	"testing"
)

func TestCarryInstalledFilesTakeNoBudget(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	write(t, filepath.Join(a, "SKILL.md"), "skill a\n")
	write(t, filepath.Join(b, "SKILL.md"), "skill b\n")
	write(t, filepath.Join(a, "node_modules/pkg/tiny.js"), "x")
	write(t, filepath.Join(a, "nested/.venv/large.bin"), "too large for this budget")
	write(t, filepath.Join(a, "run.pyc"), "x")
	for i, c := range readSkillsMax([]string{a, b}, 8, 16) {
		if len(c.Files) != 1 || string(c.Files["SKILL.md"]) != []string{"skill a\n", "skill b\n"}[i] || len(c.Left) != 0 {
			t.Errorf("skill %d: files %v, left %v; installations used the content's budget", i, keysOf(c.Files), c.Left)
		}
	}
}
