//go:build gatewayonly

package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/testenv"
)

// A saved preference or an installed client must not bring back local
// agent management on either surface. Exercise the real mux and boot page.
func TestGatewayOnly(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	if err := settings.Save(settings.Settings{
		GatewayMode:  "off",
		SessionReads: &settings.SessionReads{Asked: true, All: true},
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAGPIE_NO_ACCOUNTS", "0")
	t.Setenv("MAGPIE_NO_KEYCHAIN", "0")
	if !settings.AccountDiscoveryOff() || !settings.AccountDiscoveryOffIn(settings.Settings{}) || !settings.KeychainOff() {
		t.Fatal("Lite must leave client accounts and system keychains alone")
	}
	for _, agent := range []string{"claude", "claude-desktop", "codex", "gemini"} {
		if sessions.Reads(agent) {
			t.Fatalf("old consent enabled local %s session files", agent)
		}
	}
	was := agentsHere
	agentsHere = func() bool { t.Fatal("looked for installed agents"); return true }
	t.Cleanup(func() { agentsHere = was })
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
			boot := request("GET", "/boot.js").Body.String()
			for _, flag := range []string{`"gateway":true`, `"gatewayOnly":true`} {
				if !strings.Contains(boot, flag) {
					t.Errorf("boot.js missing %s", flag)
				}
			}
			var state struct {
				GatewayMode bool
				Agents      []json.RawMessage
			}
			r := request("GET", "/api/state")
			if r.Code != http.StatusOK || json.Unmarshal(r.Body.Bytes(), &state) != nil || !state.GatewayMode || len(state.Agents) != 0 {
				t.Errorf("state returned %d, gateway=%v agents=%d", r.Code, state.GatewayMode, len(state.Agents))
			}
			var prefs struct{ GatewayOn bool }
			r = request("GET", "/api/settings")
			if r.Code != http.StatusOK || json.Unmarshal(r.Body.Bytes(), &prefs) != nil || !prefs.GatewayOn {
				t.Errorf("settings returned %d, gateway=%v", r.Code, prefs.GatewayOn)
			}
			page := request("GET", "/").Body.String()
			if !strings.Contains(page, `id="addProvider"`) || !strings.Contains(page, `src="app.js`) || strings.Contains(page, `src="plugins.js`) {
				t.Error("expected the original provider page without the plugin manager")
			}
			for _, path := range []string{"/app.js", "/api/notices", "/api/providers"} {
				if w := request("GET", path); w.Code != http.StatusOK {
					t.Errorf("%s returned %d", path, w.Code)
				}
			}
			for _, path := range []string{"/plugins.js", "/plugins/sessions/client.js", "/api/agents/install", "/api/caller-keys/mcp", "/api/tune", "/api/login/usage", "/api/claude/mode", "/api/claude/screens", "/api/plugins", "/api/plugins/builtin", "/api/update", "/api/whatsnew", "/api/library", "/api/sessions", "/api/artifacts", "/api/davsync", "/api/usage/checkins/off"} {
				if w := request("GET", path); w.Code != http.StatusNotFound {
					t.Errorf("%s returned %d", path, w.Code)
				}
			}
			for _, path := range []string{"/api/set", "/api/caller-keys/mcp-key", "/api/caller-keys/library-key", "/api/caller-keys/memory-key", "/api/settings/account-discovery", "/api/signin", "/api/login/switch", "/api/provider/keeplogin", "/api/codex/app/reopen", "/api/settings/gateway-mode", "/api/settings/agent-telemetry", "/api/settings/guide", "/api/settings/update-skip", "/api/settings/github-token", "/api/settings/plugin-option", "/api/settings/search-api", "/api/quit/disconnect", "/api/gateway/take-over", "/api/usage/plugin-action", "/api/usage/checkin-account", "/api/usage/workbuddy-checkin", "/api/usage/codex-reset"} {
				if w := request("POST", path); w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
					t.Errorf("POST %s returned %d", path, w.Code)
				}
			}
		})
	}
}
