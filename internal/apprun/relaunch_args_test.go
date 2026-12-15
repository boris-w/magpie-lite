package apprun

import (
	"slices"
	"testing"
)

// #275: a restart to update from the open window (Windows, Linux) came
// back as the tray icon alone; it opens the window again, on its tab, and
// only a restart with the window closed stays in the tray, as autostart.
func TestRelaunchArgs(t *testing.T) {
	for _, c := range []struct {
		window bool
		view   string
		want   []string
	}{
		{true, "settings", []string{"gui", "settings"}},
		{true, "", []string{"gui"}},
		{false, "", []string{"tray"}},
		{false, "settings", []string{"tray"}},
	} {
		if got := RelaunchArgs(c.window, c.view); !slices.Equal(got, c.want) {
			t.Errorf("RelaunchArgs(%v, %q) = %q, want %q", c.window, c.view, got, c.want)
		}
	}
}
