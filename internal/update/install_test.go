package update

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestInFolder(t *testing.T) {
	root := t.TempDir()
	for _, c := range []struct {
		path string
		want bool
	}{
		{root, true},
		{filepath.Join(root, "Temp1_magpie.zip"), true},
		{strings.ToUpper(filepath.Join(root, "x")), true},
		{filepath.Dir(root), false},
		{root + "-other", false},
	} {
		if got := inFolder(c.path, root); got != c.want {
			t.Errorf("inFolder(%q) = %v, want %v", c.path, got, c.want)
		}
	}
	if inFolder(root, "") || inFolder(root, "relative") {
		t.Error("a folder that isn't absolute holds things")
	}
}
