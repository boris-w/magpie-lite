package gui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// ManTouMT (#9103): a menu bar cell of one of a provider's keys is kept by
// the key's fingerprint, so a rename keeps it and two keys named alike are
// two cells; one ticked by an older magpie, by the key's name, still shows.
func TestTrayKeyCellIsTheKeysFingerprint(t *testing.T) {
	cards := []provider.SubscriptionQuota{
		{Provider: "relay", User: "Main", Key: "aaaaaaaa01", Balance: "$4.00"},
		{Provider: "relay", User: "Build", Key: "aaaaaaaa02", Balance: "$9.50"},
	}
	if id := trayCardID(cards[1]); id != "relay|aaaaaaaa02" {
		t.Fatalf("trayCardID = %q, want the key's fingerprint", id)
	}
	now := time.Now()
	for _, c := range []struct{ id, want string }{
		{"relay|aaaaaaaa02", "$9.50"}, // renamed since it was ticked
		{"relay|Build", "$9.50"},      // an older magpie's, by the name
		{"relay|aaaaaaaa01", "$4.00"},
	} {
		got := trayPick(cards, []string{c.id}, now)
		if len(got) != 1 || got[0].Balance != c.want {
			t.Fatalf("%s: %+v, want the card of %s", c.id, got, c.want)
		}
	}
	// the old id and the fingerprint both kept: the card's cell once
	if got := trayPick(cards, []string{"relay|Build", "relay|aaaaaaaa02", "relay|aaaaaaaa01"}, now); len(got) != 2 || got[0].Balance != "$9.50" || got[1].Balance != "$4.00" {
		t.Fatalf("old and new id kept: %+v, want $9.50 once, then $4.00", got)
	}
}

// A card hidden or shown again from the Usage page reaches the menu bar at
// once, not at its next tick.
func TestUsageArrangeWakesTheMenuBar(t *testing.T) {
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
	for _, c := range []struct {
		body string
		want int
	}{
		{`{"order":["kimi"]}`, 0},
		{`{"cardsHidden":["deepseek|balance"]}`, 1},
		{`{"windowsHidden":["claude|Weekly"]}`, 2},
		{`{"cardsHidden":[]}`, 3},
	} {
		rec := httptest.NewRecorder()
		Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/api/usage/arrange", strings.NewReader(c.body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", c.body, rec.Code, rec.Body)
		}
		if woke != c.want {
			t.Fatalf("after %s the menu bar was woken %d times, want %d", c.body, woke, c.want)
		}
	}
}
