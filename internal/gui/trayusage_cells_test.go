package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// trayCards are three cards as the Usage page has them: Claude and Codex
// with a 5-hour and a weekly window, and a plan with a balance.
func trayCards() []provider.SubscriptionQuota {
	week, five := 7*24*time.Hour, 5*time.Hour
	return []provider.SubscriptionQuota{
		{Provider: "claude", Name: "Claude Code", Icon: "claude-color", User: "a@b.c", Windows: []provider.QuotaWindow{
			{Name: "Weekly", Used: 17.6, Span: week}, {Name: "5-hour", Used: 42.2, Span: five}}},
		{Provider: "codex", Name: "Codex", Icon: "codex-color", User: "x@y.z", Windows: []provider.QuotaWindow{
			{Name: "5-hour", Used: 8, Span: five}, {Name: "Weekly", Used: 100, Span: week}}},
		{Provider: "copilot", Name: "Copilot", Icon: "githubcopilot", Windows: []provider.QuotaWindow{
			{Name: "Premium", Used: 63}}},
		{Provider: "deepseek", Name: "DeepSeek", Icon: "deepseek-color", Balance: "¥12.30"},
	}
}

// An arc's flags run into the number after them in many of the logos
// (Codex's among them); the Mac's SVG drawing needs them apart.
func TestSVGArcFlags(t *testing.T) {
	for in, want := range map[string]string{
		`<path d="M19.503 0H4.496A4.496 4.496 0 000 4.496v1a.5.5 0 01-1-2.5e-1z" fill="#fff"/>`: `<path d="M 19.503 0 H 4.496 A 4.496 4.496 0 0 0 0 4.496 v 1 a .5 .5 0 0 1 -1 -2.5e-1 z" fill="#fff"/>`,
		`<path d="M1 1a2 2 0 1 1 2 2" />`: `<path d="M 1 1 a 2 2 0 1 1 2 2" />`,
		// no arc: as it was
		`<path d="M0 0L1 1" />`: `<path d="M0 0L1 1" />`,
		// what isn't a path's data is left alone
		`<svg id="a" width="1em"><path d="M0 0a1 1 0 2 1 1 1"/></svg>`: `<svg id="a" width="1em"><path d="M0 0a1 1 0 2 1 1 1"/></svg>`,
	} {
		if got := string(svgArcFlags([]byte(in))); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
	// as Codex's logo is handed to the menu bar
	b, _ := trayIconFile("codex-color")
	if !strings.Contains(string(b), "A 4.496 4.496 0 0 0 0 4.496") {
		t.Errorf("codex's logo not spaced out: %.300s", b)
	}
}

// A card's logo can be a picture the plugin gave (a stored "file:…" one),
// which the menu bar reads as the page's icons are read, in its own
// colours; anything else under "file:" is refused and the name's letter
// drawn in its place.
func TestTrayIconFileStored(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	kept, err := provider.StoreIcon(png)
	if err != nil {
		t.Fatal(err)
	}
	b, mono := trayIconFile(kept)
	if mono || string(b) != string(png) {
		t.Errorf("trayIconFile(%q) = %d bytes, mono %v", kept, len(b), mono)
	}
	// each file a refused name could reach is there, so a refusal is the
	// name's check and not a missing file
	dir := provider.IconDir()
	for _, f := range []string{filepath.Join(dir, "mine.png"), filepath.Join(dir, "..", "providers.json"), filepath.Join(dir, "0123456789abcdef.exe")} {
		if err := os.WriteFile(f, png, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{"file:mine.png", "file:../providers.json", "file:", "http://x/y.png", "file:0123456789abcdef.exe"} {
		if b, mono = trayIconFile(bad); b != nil || mono {
			t.Errorf("trayIconFile(%q) = %d bytes, mono %v", bad, len(b), mono)
		}
	}
}
