package gui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/testenv"
)

// A saved preference or an installed client must not bring back local
// agent management on either surface. Exercise the real mux and boot page.
func TestLite(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	for _, tc := range []struct {
		name string
		host Windows
	}{
		{"desktop", nil},
		{"web", webHost{func() {}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := webPageHandler(t, tc.host, nil)
			request := func(method, path string) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader("{}")))
				return w
			}
			page := request("GET", "/").Body.String()
			if !strings.Contains(page, `id="addProvider"`) || !strings.Contains(page, `src="app.js`) || strings.Contains(page, `src="plugins.js`) {
				t.Error("expected the original provider page without the plugin manager")
			}
			for _, path := range []string{"/app.js", "/plugins/library/client.js", "/api/library", "/api/caller-keys/mcp", "/api/notices", "/api/providers"} {
				if w := request("GET", path); w.Code != http.StatusOK {
					t.Errorf("%s returned %d", path, w.Code)
				}
			}
			for _, path := range []string{"/plugins.js", "/plugins/sessions/client.js", "/api/agents/install", "/api/tune", "/api/login/usage", "/api/claude/mode", "/api/claude/screens", "/api/plugins", "/api/plugins/builtin", "/api/update", "/api/whatsnew", "/api/sessions", "/api/artifacts", "/api/davsync", "/api/usage/checkins/off"} {
				if w := request("GET", path); w.Code != http.StatusNotFound {
					t.Errorf("%s returned %d", path, w.Code)
				}
			}
			for _, path := range []string{"/api/set", "/api/caller-keys/library-key", "/api/caller-keys/memory-key", "/api/settings/account-discovery", "/api/signin", "/api/login/switch", "/api/provider/keeplogin", "/api/codex/app/reopen", "/api/settings/gateway-mode", "/api/settings/agent-telemetry", "/api/settings/guide", "/api/settings/update-skip", "/api/settings/github-token", "/api/settings/plugin-option", "/api/settings/search-api", "/api/quit/disconnect", "/api/gateway/take-over", "/api/usage/plugin-action", "/api/usage/checkin-account", "/api/usage/workbuddy-checkin", "/api/usage/codex-reset"} {
				if w := request("POST", path); w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
					t.Errorf("POST %s returned %d", path, w.Code)
				}
			}
		})
	}
}

func uiTestHome(t *testing.T) http.Handler {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	return Handler(nil, nil)
}
