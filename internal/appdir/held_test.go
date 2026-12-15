package appdir

import (
	"os"
	"testing"
)

// A magpie that died between the check's two renames finds its folder
// again at the next start, never an empty one.
func TestCheckLeftoverPutBack(t *testing.T) {
	cfg, cache, _ := moveHome(t)
	if err := os.Rename(cfg, cfg+checkSuffix); err != nil {
		t.Fatal(err)
	}
	if err := Unreachable(); err != nil {
		t.Fatal(err)
	}
	checkFiles(t, cfg, cache)
}
