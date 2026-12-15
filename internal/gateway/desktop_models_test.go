package gateway

import (
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// desktopKnowsMythos, by the version a User-Agent names: 2.x takes the
// mythos effort alias, an older one does not, and a request naming no
// build is listed as before.
func TestDesktopKnowsMythos(t *testing.T) {
	for _, c := range []struct {
		ua   string
		want bool
	}{
		{"Mozilla/5.0 … Claude/2.7032.0 Chrome/… Safari/537.36", true},
		{"Mozilla/5.0 … Claude/2 Chrome/…", true},
		{"Mozilla/5.0 … Claude/1.6608.2 Chrome/… Safari/537.36", false},
		{"Mozilla/5.0 … Claude/3.0.0 Chrome/… Safari/537.36", true},
		// no build named (the Code tab's Claude Code, known by its key):
		// listed as before, by the picker alias
		{"claude-cli/2.1.295 (external, claude-desktop)", true},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36", true},
		{"", true},
	} {
		if got := desktopKnowsMythos(c.ua); got != c.want {
			t.Errorf("desktopKnowsMythos(%q) = %v, want %v", c.ua, got, c.want)
		}
	}
}

// desktopNames: the agents' list naming (provider.Labels, the Provider in
// model names setting) with the model's own id after two entries that
// still read the same, the whole catalog id where two providers of one
// name make that not enough — Desktop's menu shows the name alone, so two
// models of one provider named alike stay apart there, and short.
func TestDesktopNames(t *testing.T) {
	fresh(t)
	es := []provider.Entry{
		{ID: "a/x", Name: "X", Provider: &provider.Provider{ID: "a", Name: "A"}},
		{ID: "b/x", Name: "x", Provider: &provider.Provider{ID: "b", Name: "B"}},
		{ID: "c/y", Name: "Y", Provider: &provider.Provider{ID: "c", Name: "C"}},
		{ID: "d/z", Name: "Z", Provider: &provider.Provider{ID: "d", Name: "D"}},
		{ID: "d/z2", Name: "Z", Provider: &provider.Provider{ID: "d", Name: "D"}},
		{ID: "e/w", Name: "W", Provider: &provider.Provider{ID: "e", Name: "E"}},
		{ID: "e2/w", Name: "W", Provider: &provider.Provider{ID: "e2", Name: "E"}},
	}
	if got, want := desktopNames("claude-desktop", es), []string{"X · A", "x · B", "Y · C", "Z · D (z)", "Z · D (z2)", "W · E (e/w)", "W · E (e2/w)"}; !slices.Equal(got, want) {
		t.Fatalf("desktopNames = %q, want %q", got, want)
	}
	if err := provider.SetSuffixMode(provider.SuffixOff); err != nil {
		t.Fatal(err)
	}
	if got, want := desktopNames("claude-desktop", es), []string{"X · A", "x · B", "Y", "Z · D (z)", "Z · D (z2)", "W · E (e/w)", "W · E (e2/w)"}; !slices.Equal(got, want) {
		t.Fatalf("desktopNames (names plain) = %q, want %q", got, want)
	}
}
