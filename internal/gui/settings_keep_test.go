package gui

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/agentenv"
	"github.com/yetone/magpie/internal/settings"
)

func TestSettingsSaveKeepsCorruptFile(t *testing.T) {
	for _, tc := range []struct{ path, body string }{
		{"/api/settings", `{"theme":"light"}`},
		{"/api/settings/quota-left", `{"on":true}`},
		{"/api/settings/savings", `{"on":false}`},
		{"/api/providers/groups", `{"groups":[{"id":"g1","name":"Relays","members":["relay"]}]}`},
		{"/api/providers/groups/fold", `{"id":"g1","folded":true}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			h := t.TempDir()
			t.Setenv("HOME", h)
			t.Setenv("USERPROFILE", h)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
			t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
			t.Setenv("APPDATA", filepath.Join(h, "AppData", "Roaming"))
			t.Setenv("LOCALAPPDATA", filepath.Join(h, "AppData", "Local"))
			for _, v := range agentenv.Vars {
				t.Setenv(v, "")
			}
			if err := os.MkdirAll(settings.Dir(), 0o755); err != nil {
				t.Fatal(err)
			}
			const token = "SYNTHETIC_PRIVATE_TOKEN"
			original := []byte(`{"theme":"dark","githubToken":"` + token + `"`)
			if err := os.WriteFile(settings.Path(), original, 0o600); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body)))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("save returned %d, want a settings error", rec.Code)
			}
			if strings.Contains(rec.Body.String(), token) {
				t.Error("the error response exposed the settings contents")
			}
			if after, err := os.ReadFile(settings.Path()); err != nil || !bytes.Equal(after, original) {
				t.Errorf("the request overwrote the corrupt settings: %v", err)
			}
		})
	}
}

// What the models' page keeps in settings — names, levels, whether a model
// takes images — outlives a save of the Settings page, which never sends it.
func TestSettingsSaveKeepsModelChoices(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	if err := settings.Save(settings.Settings{
		ModelNames:   map[string]string{"p/m": "Mine"},
		ModelEfforts: map[string][]string{"p/m": {"low"}},
		ModelImages:  map[string]bool{"p/m": true},
	}); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/api/settings", strings.NewReader(`{"theme":"dark","lang":"en"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	s := settings.Load()
	if s.Theme != "dark" || s.ModelNames["p/m"] != "Mine" || len(s.ModelEfforts["p/m"]) != 1 || !s.ModelImages["p/m"] {
		t.Fatalf("theme %q names %v efforts %v images %v", s.Theme, s.ModelNames, s.ModelEfforts, s.ModelImages)
	}
}
