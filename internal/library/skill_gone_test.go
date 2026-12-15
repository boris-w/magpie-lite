package library

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Only a source read whole says a skill is gone: one left out of a fetch
// as too big is there, and a folder that can't be read is unknown.
func TestGoneFromNeedsTheSourceRead(t *testing.T) {
	tmp := t.TempDir()
	write(t, filepath.Join(tmp, "skills/here/SKILL.md"), "---\nname: here\n---\n")
	write(t, filepath.Join(tmp, "skills/file"), "not a folder")
	if err := os.MkdirAll(filepath.Join(tmp, "skills/empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{
		"skills/here":    false,
		"skills/missing": true,
		"skills/file":    true, // a file where the skill's folder was
		"skills/empty":   true, // a folder that is no skill any more
		"nothing/at/all": true,
	} {
		if got := goneFrom(tmp, path); got != want {
			t.Errorf("%s: gone %v, want %v", path, got, want)
		}
	}
	leftOut.Lock()
	leftOut.m[tmp] = []LeftOut{{Path: "skills/big", Size: 300 << 20}}
	leftOut.Unlock()
	t.Cleanup(func() { leftOut.Lock(); delete(leftOut.m, tmp); leftOut.Unlock() })
	if goneFrom(tmp, "skills/big") {
		t.Error("a skill left out as too big was called gone")
	}
	if len(leftOut.m[tmp]) != 1 {
		t.Error("asking forgot what was left out")
	}
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		return
	}
	locked := filepath.Join(tmp, "skills/locked")
	write(t, filepath.Join(locked, "SKILL.md"), "x")
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	if goneFrom(tmp, "skills/locked") {
		t.Error("a folder that couldn't be read was called gone")
	}
}
