package apprun

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Unresolvable links keep the path the program started from.
func TestResolvedKeepsUnresolvablePath(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "gone", "magpie.exe")
	if got := resolved(missing); got != missing {
		t.Fatalf("resolved(%q) = %q", missing, got)
	}
	real := filepath.Join(dir, "magpie-lite")
	writeFile(t, real, "x")
	want, _ := filepath.EvalSymlinks(real)
	if got := resolved(real); got != want {
		t.Fatalf("resolved(%q) = %q, want %q", real, got, want)
	}
}
