package library

import (
	"os"
	"runtime"
	"slices"
	"testing"
)

func TestWithPath(t *testing.T) {
	sep := string(os.PathListSeparator)
	key := "PATH"
	if runtime.GOOS == "windows" {
		key = "Path" // as os.Environ spells it there
	}
	got := withPath([]string{"A=1", key + "=x" + sep + "y"}, "z")
	if want := []string{"A=1", key + "=x" + sep + "y" + sep + "z"}; !slices.Equal(got, want) {
		t.Fatalf("withPath = %q, want %q", got, want)
	}
	if got := withPath([]string{"A=1"}, "z"); !slices.Equal(got, []string{"A=1", "PATH=z"}) {
		t.Fatalf("no PATH: withPath = %q", got)
	}
}
