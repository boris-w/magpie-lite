package provider

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every error that says no read was made ("not read yet: …") is a
// deferred read, not a failed one: agy-tui's (errAgyTUINotAsked) was left
// out of readDeferred's list while agy-cli's was in, so a kept reading
// carried it as why the read failed.
func TestEveryNotReadYetIsDeferred(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	said := regexp.MustCompile(`errors\.New\("(not read yet: [^"]*)"\)`)
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range said.FindAllStringSubmatch(string(b), -1) {
			n++
			if !readDeferred(m[1]) {
				t.Errorf("%s: %q is not a deferred read", f, m[1])
			}
		}
	}
	if n == 0 {
		t.Fatalf("found %d \"not read yet\" errors, want at least one", n)
	}
}
