package gateway

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

// A settings file that can't be read hides the content: a switch the user
// turned off isn't taken for on.
func TestUnreadableSettingsHideRequestText(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if !HidesRequestText() {
		t.Fatal("a new install shows request content before opt-in")
	}
	if err := os.MkdirAll(filepath.Dir(settings.Path()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings.Path(), []byte(`{"hideRequestText": tr`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !HidesRequestText() {
		t.Fatal("an unreadable settings file shows request content")
	}
}

func optInRequestText(t *testing.T) {
	t.Helper()
	s := settings.Load()
	s.ShowRequestText = true
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
}
