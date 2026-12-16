package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Each route belongs to either an available CLI command or a UI operation.
var cliForRoute = map[string]string{
	"GET /api/account-groups":              "magpie gateway-key groups",
	"GET /api/caller-keys":                 "magpie gateway-key list",
	"GET /api/caller-keys/account-windows": "magpie quota",
	"GET /api/groups":                      "magpie groups",
	"GET /api/library":                     "magpie library",
	"GET /api/model-price":                 "magpie model price",
	"GET /api/model-price/models":          "magpie model price <model> like",
	"GET /api/providers":                   "magpie providers",
	"GET /api/usage":                       "magpie usage",
	"GET /api/usage/quotas":                "magpie quota",
	"GET /api/usage/quotas/history":        "magpie quota history",
	"GET /api/usage/requests.csv":          "magpie usage --csv",
	"POST /api/account-groups/{action}":    "magpie gateway-key groups",
	"POST /api/caller-keys/{action}":       "magpie gateway-key",
	"POST /api/groups/{action}":            "magpie group",
	"POST /api/library/skills/diff":        "magpie library skill diff",
	"POST /api/library/{what}/{action}":    "magpie library",
	"POST /api/model-price":                "magpie model price",
	"POST /api/provider/{action}":          "magpie provider",
	"POST /api/providers/delete":           "magpie provider rm",
	"POST /api/settings/context-cap":       "magpie model context-cap",
	"POST /api/settings/context-cap-mode":  "magpie model context-cap",
}

// The source file identifies the GUI implementation for a UI-only operation.
var notYet = map[string]string{
	"GET /api/appearance/css":                    "appearance.go",
	"GET /api/appearance/wallpaper":              "appearance.go",
	"GET /api/caller-keys/mcp":                   "caller_keys.go",
	"GET /api/caller-keys/models":                "caller_keys.go",
	"GET /api/catalog/models":                    "catalog_models.go",
	"GET /api/dev/wait":                          "dev_on.go",
	"GET /api/fonts":                             "fonts.go",
	"GET /api/gateway/call":                      "providers.go",
	"GET /api/gateway/held/{name}":               "trace.go",
	"GET /api/gateway/history":                   "trace.go",
	"GET /api/gateway/route":                     "trace.go",
	"GET /api/gateway/trace":                     "trace.go",
	"GET /api/groups/draft":                      "group_draft.go",
	"GET /api/groups/saved":                      "group_savings.go",
	"GET /api/groups/saved/proof":                "group_savings.go",
	"GET /api/groups/savings":                    "group_savings.go",
	"GET /api/icons/{name}":                      "providers.go",
	"GET /api/image-reader":                      "imagereader.go",
	"GET /api/import/{id}":                       "importlink.go",
	"GET /api/lanes":                             "providers.go",
	"GET /api/library/check/servers":             "library.go",
	"GET /api/library/check/skills":              "library.go",
	"GET /api/library/download":                  "library.go",
	"GET /api/library/icon":                      "library.go",
	"GET /api/library/market/servers":            "library.go",
	"GET /api/library/market/skills":             "library.go",
	"GET /api/library/mcp-icon/{name}":           "library.go",
	"GET /api/library/mcp-signin/{id}":           "library.go",
	"GET /api/library/skill":                     "library.go",
	"GET /api/model-speeds":                      "speeds.go",
	"GET /api/notices":                           "api.go",
	"GET /api/omarchy":                           "api.go",
	"GET /api/omarchy/widget":                    "omarchy.go",
	"GET /api/openrouter/endpoints":              "openrouter_upstream.go",
	"GET /api/passkeys":                          "passkey.go",
	"GET /api/privacy-model":                     "privacymodel.go",
	"GET /api/provider-keys":                     "caller_keys.go",
	"GET /api/ram":                               "ramuse.go",
	"GET /api/settings":                          "api.go",
	"GET /api/settings/https":                    "https.go",
	"GET /api/state":                             "api.go",
	"GET /api/upstream":                          "providers.go",
	"GET /api/usage/deleted/into":                "usage.go",
	"GET /api/usage/groups":                      "group_tokens.go",
	"GET /api/usage/heatmap":                     "usage.go",
	"GET /api/usage/mcp":                         "usage.go",
	"GET /api/usage/quotas/history/holds":        "usage.go",
	"GET /api/usage/requests":                    "usage.go",
	"GET /api/usage/traffic":                     "usage.go",
	"GET /api/web-page":                          "apppage.go",
	"POST /api/appearance/wallpaper":             "appearance.go",
	"POST /api/client-connection":                "client_connection.go", // local preview and confirmation in Providers
	"POST /api/config/repair":                    "config_repair.go",
	"POST /api/copy":                             "providers.go",
	"POST /api/dev/import":                       "dev_on.go",
	"POST /api/gateway/held/reveal":              "api.go",
	"POST /api/gateway/pause":                    "gatewaypause.go",
	"POST /api/gateway/restart":                  "gateway_takeover.go",
	"POST /api/gateway/unrest":                   "trace.go",
	"POST /api/groups/draft":                     "group_draft.go",
	"POST /api/groups/patterns":                  "group_draft.go",
	"POST /api/groups/plan":                      "group_draft.go",
	"POST /api/groups/replay":                    "group_draft.go",
	"POST /api/icons":                            "providers.go",
	"POST /api/icons/favicon":                    "providers.go",
	"POST /api/icons/url":                        "providers.go",
	"POST /api/image-reader":                     "imagereader.go",
	"POST /api/import/icon":                      "importlink.go",
	"POST /api/keys/{action}":                    "providers.go",
	"POST /api/library/check/market":             "library.go",
	"POST /api/library/check/market-server":      "library.go",
	"POST /api/library/download/cancel":          "library.go",
	"POST /api/library/market/about":             "library.go",
	"POST /api/library/market/translate":         "library.go",
	"POST /api/library/mcp-account":              "library.go",
	"POST /api/library/mcp-icon":                 "library.go",
	"POST /api/library/mcp-signin":               "library.go",
	"POST /api/library/mcp-signin/{id}/callback": "library.go",
	"POST /api/library/mcp-signin/{id}/cancel":   "library.go",
	"POST /api/library/mcp-signout":              "library.go",
	"POST /api/library/mcp/check":                "library.go",
	"POST /api/library/mcp/config":               "library.go",
	"POST /api/library/mcp/reconnect":            "library.go",
	"POST /api/library/projects/choose":          "library.go",
	"POST /api/library/reveal":                   "library.go",
	"POST /api/library/skills/check":             "library.go",
	"POST /api/library/skills/probe":             "library.go",
	"POST /api/library/skills/regroup":           "library.go",
	"POST /api/local-hosts":                      "localhosts.go",
	"POST /api/masking/import":                   "masking.go",
	"POST /api/masking/preview":                  "masking.go",
	"POST /api/masking/words/export":             "masking.go",
	"POST /api/omarchy/widget":                   "omarchy.go",
	"POST /api/open":                             "providers.go",
	"POST /api/page-away":                        "api.go",
	"POST /api/passkeys/add":                     "passkey.go",
	"POST /api/passkeys/options":                 "passkey.go",
	"POST /api/passkeys/remove":                  "passkey.go",
	"POST /api/pipelines/check":                  "api.go",
	"POST /api/privacy-model":                    "privacymodel.go",
	"POST /api/provider-keys":                    "caller_keys.go",
	"POST /api/providers/arrange":                "providers.go",
	"POST /api/providers/groups":                 "provgroups.go",
	"POST /api/providers/groups/fold":            "provgroups.go",
	"POST /api/proxies/delete":                   "proxies.go",
	"POST /api/proxies/save":                     "proxies.go",
	"POST /api/proxies/test":                     "proxies.go",
	"POST /api/proxy/check":                      "api.go",
	"POST /api/relay-check":                      "api.go",
	"POST /api/restart":                          "restart.go",
	"POST /api/served/check":                     "api.go",
	"POST /api/served/stats":                     "api.go",
	"POST /api/settings":                         "api.go",
	"POST /api/settings/allowips":                "api.go",
	"POST /api/settings/bare-ids":                "api.go",
	"POST /api/settings/busy-load":               "api.go",
	"POST /api/settings/cors":                    "api.go",
	"POST /api/settings/disabled-models":         "api.go",
	"POST /api/settings/group-tokens":            "api.go",
	"POST /api/settings/https":                   "https.go",
	"POST /api/settings/https/ca":                "https.go",
	"POST /api/settings/https/import":            "https.go",
	"POST /api/settings/https/remove":            "https.go",
	"POST /api/settings/https/trust":             "https.go",
	"POST /api/settings/join":                    "join.go",
	"POST /api/settings/lan":                     "api.go",
	"POST /api/settings/localkey":                "api.go",
	"POST /api/settings/log/reveal":              "api.go",
	"POST /api/settings/mtls":                    "mtls.go",
	"POST /api/settings/mtls/issue":              "mtls.go",
	"POST /api/settings/mtls/revoke":             "mtls.go",
	"POST /api/settings/open-window":             "api.go",
	"POST /api/settings/panel-shortcut":          "api.go",
	"POST /api/settings/port":                    "api.go",
	"POST /api/settings/quota-every":             "api.go",
	"POST /api/settings/quota-left":              "api.go",
	"POST /api/settings/quota-reads":             "api.go",
	"POST /api/settings/redact-actions":          "api.go",
	"POST /api/settings/redact-allow":            "api.go",
	"POST /api/settings/redact-route":            "api.go",
	"POST /api/settings/redact-rule":             "api.go",
	"POST /api/settings/redact-rules":            "api.go",
	"POST /api/settings/reveal":                  "api.go",
	"POST /api/settings/savings":                 "api.go",
	"POST /api/settings/text-size":               "api.go",
	"POST /api/settings/tunnels":                 "api.go",
	"POST /api/sync":                             "api.go",
	"POST /api/usage/arrange":                    "api.go",
	"POST /api/usage/clear":                      "usage.go",
	"POST /api/usage/deleted":                    "usage.go",
	"POST /api/usage/quotas/refresh":             "usage.go",
	"POST /api/usage/requests/export":            "usage.go",
	"POST /api/web-page":                         "apppage.go",
	"POST /api/window/{action}":                  "api.go",
}

// guiRoutes are the /api routes internal/gui serves, as "METHOD /path".
func guiRoutes(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "gui", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`HandleFunc\("([A-Z]+ /api/[^"]*)"`)
	var routes []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			routes = append(routes, m[1])
		}
	}
	slices.Sort(routes)
	routes = slices.Compact(routes)
	if len(routes) < 140 {
		t.Fatalf("read %d routes from internal/gui", len(routes))
	}
	return routes
}

// Every route the window serves has a command, or is named in notYet;
// none is in both, and neither names a route that's gone. Every command
// named is one magpie has.
func TestEveryRouteHasACommandOrIsNamed(t *testing.T) {
	routes := guiRoutes(t)
	cmds := runCommands(t)
	for _, r := range routes {
		cmd, has := cliForRoute[r]
		_, later := notYet[r]
		switch {
		case has && later:
			t.Errorf("%s has a command (%s) and is in notYet: take it out of notYet", r, cmd)
		case !has && !later:
			t.Errorf("%s has no command: name the one that does what it does in cliForRoute, or say why there's none yet in notYet", r)
		}
	}
	for r, cmd := range cliForRoute {
		if !slices.Contains(routes, r) {
			t.Errorf("cliForRoute names %s, which internal/gui doesn't serve", r)
		}
		f := strings.Fields(cmd)
		if len(f) < 2 || f[0] != "magpie" || !slices.Contains(cmds, f[1]) {
			t.Errorf("%s: %q isn't a magpie command", r, cmd)
		}
	}
	for r := range notYet {
		if !slices.Contains(routes, r) {
			t.Errorf("notYet names %s, which internal/gui doesn't serve", r)
		}
	}
}
