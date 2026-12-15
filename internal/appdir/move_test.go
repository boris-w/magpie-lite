package appdir

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// moveHome is a sandbox with magpie's folders in it, each with files: the
// config with a nested file and a link, the cache with one file.
func moveHome(t *testing.T) (cfg, cache, disk string) {
	t.Helper()
	r := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(r, "home", ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(r, "home", ".cache"))
	cfg, cache = Config(), Cache()
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(cfg, "providers.json"), "providers")
	write(filepath.Join(cfg, "skills", "a", "SKILL.md"), "skill")
	write(filepath.Join(cache, "calls", "1.json"), "call")
	if runtime.GOOS != "windows" {
		if err := os.Symlink("skills/a", filepath.Join(cfg, "current")); err != nil {
			t.Fatal(err)
		}
	}
	disk = filepath.Join(r, "ssd")
	if err := os.MkdirAll(disk, 0o755); err != nil {
		t.Fatal(err)
	}
	return cfg, cache, disk
}

func readThrough(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func checkFiles(t *testing.T, cfg, cache string) {
	t.Helper()
	if got := readThrough(t, filepath.Join(cfg, "providers.json")); got != "providers" {
		t.Fatalf("providers.json = %q", got)
	}
	if got := readThrough(t, filepath.Join(cfg, "skills", "a", "SKILL.md")); got != "skill" {
		t.Fatalf("SKILL.md = %q", got)
	}
	if got := readThrough(t, filepath.Join(cache, "calls", "1.json")); got != "call" {
		t.Fatalf("cache file = %q", got)
	}
	if runtime.GOOS != "windows" {
		if got := readThrough(t, filepath.Join(cfg, "current", "SKILL.md")); got != "skill" {
			t.Fatalf("a link in the folder = %q", got)
		}
	}
}
