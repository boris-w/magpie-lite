package cli

import "testing"

func TestServesPages(t *testing.T) {
	for _, args := range [][]string{nil, {"web"}, {"serve"}, {"tray"}, {"app"}, {"gui", "settings"}, {"panel"}, {"-Embedding"}} {
		if !servesPages(args) {
			t.Errorf("%q serves no pages, want it to", args)
		}
	}
	for _, args := range [][]string{{"models"}, {"library", "mcp"}, {"providers"}} {
		if servesPages(args) {
			t.Errorf("%q serves pages, want it not to", args)
		}
	}
	if servesPages([]string{"magpie://import?x"}) != hasGUI {
		t.Errorf("a magpie: link serves pages %v, want it to as the app opens it (%v)", !hasGUI, hasGUI)
	}
}
