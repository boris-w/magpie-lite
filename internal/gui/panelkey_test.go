package gui

import (
	"testing"
)

func TestPanelShortcutNames(t *testing.T) {
	for _, c := range []struct{ in, goos, want string }{
		{"", "darwin", ""},
		{"Cmd+Shift+m", "darwin", "Shift+Cmd+M"},
		{"Option+Ctrl+Space", "darwin", "Ctrl+Option+Space"},
		{"Super+Alt+k", "linux", "Alt+Super+K"},
		{"Cmd+K", "windows", "Super+K"},
		{"Option+1", "windows", "Alt+1"},
		{"F5", "windows", "F5"},
		{"Shift+F20", "linux", "Shift+F20"},
	} {
		got, err := panelShortcut(c.in, c.goos)
		if err != nil || got != c.want {
			t.Errorf("panelShortcut(%q, %s) = %q, %v; want %q", c.in, c.goos, got, err, c.want)
		}
	}
	// a key typing needs, a key no system's table has, a made-up modifier
	for _, in := range []string{"K", "Shift+K", "Ctrl+Tab", "Ctrl+F21", "Ctrl+", "Hyper+K", "Ctrl+KK", "Cmd+;"} {
		if got, err := panelShortcut(in, "darwin"); err == nil {
			t.Errorf("panelShortcut(%q) = %q, want refused", in, got)
		}
	}
}

func TestWaylandSession(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, c := range []struct {
		goos string
		env  map[string]string
		want bool
	}{
		{"linux", map[string]string{"XDG_SESSION_TYPE": "wayland"}, true},
		{"linux", map[string]string{"XDG_SESSION_TYPE": "x11", "WAYLAND_DISPLAY": "wayland-1"}, false},
		{"linux", map[string]string{"WAYLAND_DISPLAY": "wayland-1"}, true},
		{"linux", map[string]string{}, false},
		{"darwin", map[string]string{"XDG_SESSION_TYPE": "wayland"}, false},
	} {
		if got := waylandSession(c.goos, env(c.env)); got != c.want {
			t.Errorf("waylandSession(%s, %v) = %v", c.goos, c.env, got)
		}
	}
	if got := shellWord("/opt/My Apps/magpie"); got != `'/opt/My Apps/magpie'` {
		t.Errorf("shellWord: %s", got)
	}
}
