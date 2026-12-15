package gui

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

// The mark is an SVG AppKit reads (the menu bar's NSImage) and the page
// draws: well-formed, square, filled black, nothing fetched.
func TestTrayAnthropicMarkSVG(t *testing.T) {
	d := xml.NewDecoder(bytes.NewReader(trayAnthropicMark))
	paths := 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "path" {
			paths++
		}
	}
	if paths != 2 || !bytes.Contains(trayAnthropicMark, []byte(`viewBox="0 0 24 24"`)) || bytes.Contains(trayAnthropicMark, []byte("href")) {
		t.Fatalf("the mark: %s", trayAnthropicMark)
	}
}

// Settings saves the choice, and the menu bar is drawn again at once with
// it, not at its next tick.
func TestTrayAnthropicMarkSaved(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("APPDATA", filepath.Join(h, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(h, "AppData", "Local"))
	woke := 0
	was := onTrayUsage
	onTrayUsage = func() { woke++ }
	t.Cleanup(func() { onTrayUsage = was })
	// as the page posts: every setting it was drawn with (prefsKeep), one changed
	post := func(on bool) *httptest.ResponseRecorder {
		var body map[string]any
		b, _ := json.Marshal(settings.Load())
		if err := json.Unmarshal(b, &body); err != nil {
			t.Fatal(err)
		}
		body["trayAnthropicMark"] = on
		b, _ = json.Marshal(body)
		rec := httptest.NewRecorder()
		Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/api/settings", bytes.NewReader(b)))
		return rec
	}
	post(false) // the page's first save, everything as it is
	woke = 0
	for _, c := range []struct {
		on   bool
		woke int
	}{
		{true, 1},
		{true, 1}, // saved again unchanged
		{false, 2},
	} {
		rec := post(c.on)
		if rec.Code != http.StatusOK {
			t.Fatalf("%v: %d %s", c.on, rec.Code, rec.Body)
		}
		if got := settings.Load().TrayAnthropicMark; got != c.on {
			t.Fatalf("after %v the mark is %v", c.on, got)
		}
		if woke != c.woke {
			t.Fatalf("after %v the menu bar was woken %d times, want %d", c.on, woke, c.woke)
		}
	}
}
