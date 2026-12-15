package library

import (
	"os"
	"path/filepath"
	"testing"
)

// A DSH_HOME naming DS Bot's folder (#5624) doesn't make that folder dsh's
// in the Library too: DS Bot's target has it, and dsh none, so no two
// agents' rows are written into one patch list.
func TestDshNotOnDsbotHome(t *testing.T) {
	h := sandbox(t)
	home := filepath.Join(h, ".ds-bot")
	write(t, filepath.Join(home, "profiles", "ds-bot", "cordis.patch.yml"), "[]\n")
	t.Setenv("DSH_HOME", home)
	if err := os.MkdirAll(filepath.Join(h, ".dsh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if targetByID("ds-bot") == nil {
		t.Fatal("ds-bot: no target")
	}
	if tg := targetByID("dsh"); tg != nil {
		t.Fatalf("dsh given DS Bot's folder: %+v", tg.MCP)
	}
}
