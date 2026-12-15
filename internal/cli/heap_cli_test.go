package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// heapDir is a home of its own and a working folder in it, the one magpie
// heap writes its file to.
func heapDir(t *testing.T) (root, dir string) {
	t.Helper()
	root = helpHome(t)
	dir = filepath.Join(root, "work")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return root, dir
}
