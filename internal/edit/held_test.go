package edit

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/filememo"
)

func writeAged(t *testing.T, path, text string, at time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// A write that leaves a file as it is keeps what is held of every file:
// a sync writes each agent's files each round, almost always unchanged.
func TestUnchangedWriteKeepsWhatIsHeld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeAged(t, path, `{"a": 1}`, time.Now().Add(-time.Hour))
	release := filememo.Hold()
	defer release()
	GetJSON(path, "a")
	g := filememo.Gen()
	if err := SetJSON(path, KV{"a", 1}); err != nil {
		t.Fatal(err)
	}
	if filememo.Gen() != g {
		t.Fatal("an unchanged write forgot what was held")
	}
	if err := SetJSON(path, KV{"a", 2}); err != nil {
		t.Fatal(err)
	}
	if filememo.Gen() == g {
		t.Fatal("a write that changed the file kept what was held")
	}
}
