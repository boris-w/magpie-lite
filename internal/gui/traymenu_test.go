package gui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

// A language changed on the Settings page relabels the tray menu; a save
// that leaves it as it was doesn't.
func TestSettingsLangRelabelsTray(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	if err := settings.Save(settings.Settings{Lang: "en"}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	onLang = func() { calls++ }
	t.Cleanup(func() { onLang = nil })
	post := func(body string) {
		rec := httptest.NewRecorder()
		Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/api/settings", strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	}
	post(`{"theme":"dark","lang":"en"}`)
	if calls != 0 {
		t.Fatalf("relabelled %d times with the language unchanged", calls)
	}
	post(`{"theme":"dark","lang":"zh"}`)
	if calls != 1 {
		t.Fatalf("relabelled %d times after en → zh, want 1", calls)
	}
	if l := trayMenuLabels(trayLang(settings.Load().Lang, systemLang), "1", "", false); l.quit != "退出 magpie" {
		t.Fatalf("after the change the menu reads %+v", l)
	}
}
