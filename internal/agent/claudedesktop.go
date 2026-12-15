package agent

// Claude Desktop runs on a third-party gateway in its "3p" deployment mode:
// no Anthropic sign-in, and its Code and Cowork tabs work on any plan (a
// Free account signed in sees only "Get Claude Code" there). The mode is
// claude_desktop_config.json's deploymentMode, in its own folder and in
// Claude-3p beside it; the gateway is a profile in Claude-3p/configLibrary,
// the one _meta.json applies. magpie writes "3p" in both, but Desktop reads
// only Claude-3p's, and not even that one when the profile disables its
// chooser (desktop3p):
//
//	Claude/claude_desktop_config.json      {"deploymentMode":"3p",…}
//	Claude-3p/claude_desktop_config.json   {"deploymentMode":"3p",…}
//	Claude-3p/configLibrary/<id>.json      {"inferenceProvider":"gateway",
//	  "inferenceGatewayBaseUrl":"http://127.0.0.1:3425",
//	  "inferenceGatewayApiKey":"magpie-claude-desktop",
//	  "inferenceGatewayAuthScheme":"bearer",
//	  "disableDeploymentModeChooser":true,"coworkEgressAllowedHosts":["*"],
//	  "toolSearchEnabled":true}
//	Claude-3p/configLibrary/_meta.json     {"appliedId":"<id>",
//	  "entries":[…,{"id":"<id>","name":"magpie"}]}
//
// as CC Switch writes them (claude_desktop_config.rs). The folders are in
// ~/Library/Application Support on macOS, %LOCALAPPDATA% on Windows (the
// MSIX package's LocalCache\Local for a packaged Desktop) and
// $XDG_CONFIG_HOME on Linux, as internal/desktopdir finds them. A
// packaged Desktop gets all of it twice, in the package's folders and the
// real ones: up to 2.x it reads the package's copy, from 2.31226 the real
// %LOCALAPPDATA%\Claude-3p (desktopdir.Sets). With no inferenceModels Desktop lists the
// gateway's /v1/models, which the gateway gives it by ids it keeps (see
// gateway/desktop.go). Desktop reads all this at start-up only.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/yetone/magpie/internal/desktopdir"
	"github.com/yetone/magpie/internal/edit"
)

// desktopProfileID is magpie's profile in Desktop's configLibrary: a
// UUID like the ones Desktop makes, its last part "magpie" in hex.
const desktopProfileID = "00000000-0000-4000-8000-6d6167706965"

// desktopPaths are the files and folders magpie writes for Claude Desktop.
type desktopPaths struct {
	key                 string // the stash's keys end with it: "" or ".package"
	dir, dir3p          string // Claude, Claude-3p
	config, config3p    string // their claude_desktop_config.json
	library, meta, prof string // configLibrary, its _meta.json, magpie's profile
	// Desktop's own settings (config.json, its "locale" among them) in its
	// userData signed in with Anthropic (desktopdir's Data: Claude, or
	// %APPDATA%\Claude on Windows) and in Claude-3p, its userData in 3p
	// mode. magpie only ever adds the language to the second.
	app, app3p string
	// mcpFrom is the claude_desktop_config.json whose MCP servers the 3p
	// mode is given (desktopCarryMCP): the one in Desktop's userData signed
	// in with Anthropic (desktopdir's Data), where Settings → Developer
	// writes them. That is config's on a Mac and Linux, but on Windows
	// %APPDATA%\Claude's, not the %LOCALAPPDATA%\Claude magpie writes the
	// mode into, and for the isolated Desktop the user's own Claude's.
	mcpFrom string
}

func desktopPathsOf(dir, dir3p string) desktopPaths {
	lib := filepath.Join(dir3p, "configLibrary")
	return desktopPaths{
		dir: dir, dir3p: dir3p,
		config:   filepath.Join(dir, "claude_desktop_config.json"),
		config3p: filepath.Join(dir3p, "claude_desktop_config.json"),
		library:  lib, meta: filepath.Join(lib, "_meta.json"), prof: filepath.Join(lib, desktopProfileID+".json"),
		app: filepath.Join(dir, "config.json"), app3p: filepath.Join(dir3p, "config.json"),
		mcpFrom: filepath.Join(dir, "claude_desktop_config.json"),
	}
}

// desktopUsualSets are those of every set of Desktop's folders, Find's
// first: for a packaged Desktop the package's and the real ones, each with
// its own stash.
func desktopUsualSets(goos, home string, getenv func(string) string) []desktopPaths {
	var out []desktopPaths
	sets := desktopdir.Sets(goos, home, getenv)
	own := desktopOwnData(sets)
	for _, d := range sets {
		p := desktopPathsOf(d.Mode, d.ThreeP)
		p.app = filepath.Join(d.Data, "config.json")
		p.mcpFrom = filepath.Join(own, "claude_desktop_config.json")
		if d.Package != "" {
			p.key = ".package"
		}
		out = append(out, p)
	}
	return out
}

// desktopOwnData is the userData the user's Desktop runs in signed in
// with Anthropic, of every set's Data: the one it last ran in, else
// Find's. Its claude_desktop_config.json holds the MCP servers the user
// added, and each set's 3p folder is given them: an MSIX Desktop keeps
// them in its package's Roaming\Claude, and one build of it or another
// reads the package's 3p folder or the usual one (desktopdir.Sets).
func desktopOwnData(sets []desktopdir.Dirs) string {
	own, last := sets[0].Data, time.Time{}
	for _, d := range sets {
		if t := desktopdir.LastRun(d.Data); t.After(last) {
			own, last = d.Data, t
		}
	}
	return own
}

// DesktopProfiles are the profiles of magpie's that Claude Desktop applies
// on magpie's gateway, the isolated Desktop's (Claude Magpie) for twin and
// the user's own Desktop's sets otherwise: a set on magpie whose
// _meta.json applies magpie's profile. A remote MCP server goes to Desktop
// in 3p mode only as one of the profile's managedMcpServers (the library's
// desktop_managed.go): its claude_desktop_config.json runs commands alone.
// A set off magpie, or applying a profile the user imported
// (desktopAppliedGateway), has none: that profile is theirs.
func DesktopProfiles(home string) []string {
	ps := desktopUsualSets(desktopdir.OS, home, os.Getenv)
	var out []string
	for _, p := range ps {
		if id, _ := edit.GetJSON(p.meta, "appliedId"); id != desktopProfileID || !desktopWired(p) {
			continue
		}
		if b, err := os.ReadFile(p.prof); err != nil || !desktopObjectBytes(b) {
			continue
		}
		out = append(out, p.prof)
	}
	return out
}

// desktopWired: _meta.json lists magpie's profile.
func desktopWired(p desktopPaths) bool {
	entries, _, err := desktopEntries(p.meta)
	return err == nil && slices.ContainsFunc(entries, desktopOurs)
}

// desktopEntries reads _meta.json's entries, and whether the file is there.
func desktopEntries(meta string) ([]json.RawMessage, bool, error) {
	b, err := edit.Read(meta)
	if err != nil || b == nil {
		return nil, false, err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, true, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, true, errors.New(meta + ": not a JSON object")
	}
	var entries []json.RawMessage
	if raw, ok := doc["entries"]; ok {
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, true, errors.New(meta + ": entries is not a list")
		}
	}
	return entries, true, nil
}

func desktopEntryID(raw json.RawMessage) string {
	var e struct {
		ID string `json:"id"`
	}
	json.Unmarshal(raw, &e)
	return e.ID
}

func desktopOurs(raw json.RawMessage) bool { return desktopEntryID(raw) == desktopProfileID }

// desktopObjectBytes: b is a JSON object.
func desktopObjectBytes(b []byte) bool {
	var m map[string]json.RawMessage
	return json.Unmarshal(b, &m) == nil && m != nil
}
