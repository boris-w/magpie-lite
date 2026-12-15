package agent

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/usage"
)

// LibraryClients describes configuration locations. A library read only
// checks for these paths. No client executable or sign-in is needed.
func LibraryClients() []*Agent {
	home, cfg := homes()
	var out []*Agent
	add := func(id, name, icon, dir, file string, aliases ...string) {
		if dir == "" {
			return
		}
		dir = filepath.Clean(dir)
		var path string
		if file != "" {
			path = filepath.Join(dir, filepath.FromSlash(file))
		}
		out = append(out, &Agent{ID: id, Name: name, Icon: icon, Aliases: aliases, UA: clientUA[id], Dir: dir, Path: path, Home: home})
	}
	in := func(dir string) string { return filepath.Join(home, filepath.FromSlash(dir)) }
	env := func(key, def string) string {
		if v := appdir.Getenv(key); filepath.IsAbs(v) {
			return v
		}
		return in(def)
	}
	add("claude", "Claude Code", "claudecode-color", appdir.ClaudeDirIn(home), "settings.json", "cc", "claude-code")
	add("cc-haha", "cc-haha", "claudecode-color", filepath.Join(appdir.ClaudeDirIn(home), "cc-haha"), "")
	add("codex", "Codex", "codex-color", appdir.CodexHomeIn(home), "config.toml")
	add("gemini", "Gemini CLI", "geminicli-color", in(".gemini"), "settings.json", "gemini-cli")
	add("agy", "Antigravity CLI", "antigravity-color", in(".gemini/antigravity-cli"), "settings.json", "antigravity-cli")
	opencodeDir := filepath.Join(cfg, "opencode")
	if p := appdir.Getenv("OPENCODE_CONFIG_DIR"); filepath.IsAbs(p) {
		opencodeDir = p
	}
	oc := opencodeDir
	ocFile := "opencode.json"
	if _, err := os.Stat(filepath.Join(oc, "opencode.jsonc")); err == nil {
		ocFile = "opencode.jsonc"
	}
	add("opencode", "OpenCode", "opencode", oc, ocFile, "oc")
	add("mimocode", "MiMo Code", "mimo", filepath.Join(cfg, "mimocode"), "mimocode.json")
	add("cursor", "Cursor", "cursor", in(".cursor"), "mcp.json", "cursor-agent")
	add("copilot", "Copilot CLI", "githubcopilot", env("COPILOT_HOME", ".copilot"), "mcp-config.json", "github-copilot")
	add("goose", "Goose", "goose", filepath.Join(cfg, "goose"), "config.yaml")
	add("crush", "Crush", "crush", filepath.Join(cfg, "crush"), "crush.json")
	zedDir := filepath.Join(cfg, "zed")
	if p := appdir.Getenv("MAGPIE_ZED_CONFIG_DIR"); filepath.IsAbs(p) {
		zedDir = p
	}
	add("zed", "Zed", "zed", zedDir, "settings.json")
	add("cline", "Cline", "cline", env("CLINE_DIR", ".cline"), "data/settings/cline_mcp_settings.json")
	add("kiro-cli", "Kiro CLI", "kiro-color", in(".kiro"), "settings/mcp.json")
	add("droid", "Droid", "factory", in(".factory"), "mcp.json", "factory")
	add("devin", "Devin", "devin", filepath.Join(cfg, "devin"), "mcp_config.json")
	add("codebuddy", "CodeBuddy", "codebuddy-color", env("CODEBUDDY_CONFIG_DIR", ".codebuddy"), "mcp.json")
	add("qwen", "Qwen Code", "qwen-color", env("QWEN_HOME", ".qwen"), "settings.json", "qwen-code")
	add("hermes", "Hermes Agent", "hermes", env("HERMES_HOME", ".hermes"), "config.yaml", "hermes-agent")
	kimi, _ := KimiDir(home)
	add("kimi", "Kimi Code", "kimi", kimi, "mcp.json", "kimi-code")
	add("pi", "Pi", "pi", env("PI_CODING_AGENT_DIR", ".pi/agent"), "mcp.json", "pi-coding-agent")
	add("omp", "omp", "omp", in(".omp/agent"), "mcp.json", "oh-my-pi")
	add("commandcode", "Command Code", "commandcode", in(".commandcode"), "mcp.json")
	add("minimax-code", "MiniMax Code", "minimax-color", env("MINIMAX_DATA_DIR", ".minimax"), "mcp.json")
	add("antigravity", "Antigravity", "antigravity-color", in(".gemini/antigravity"), "", "antigravity-app")
	add("deveco", "DevEco", "deveco", filepath.Join(cfg, "deveco"), "deveco.jsonc")
	dsBot := in(".ds-bot")
	if d := env("DSH_HOME", ".dsh"); d != dsBot {
		add("dsh", "dsh", "deepseek-color", d, "config.yaml", "deepseek-harness")
	}
	add("ds-bot", "DS Bot", "ds-bot", dsBot, "config.yaml")
	add("pi-desktop", "PI-Desktop", "pi-desktop", in(".pi-desktop"), "")
	add("claude-science", "Claude Science", "claude-color", in(".claude-science"), "")
	add("openmausbot", "OpenMausBot", "openmausbot", env("OMB_DATA_DIR", ".openmausbot"), "")
	add("liveagent", "LiveAgent", "liveagent", env("LIVEAGENT_HOME", ".liveagent"), "config.json.live-mcp.json")
	var cindy string
	var last time.Time
	for _, d := range CindyFolders() {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			continue
		}
		if at := cindyUsed(d); cindy == "" || at.After(last) {
			cindy, last = d, at
		}
	}
	add("cindy", "Cindy", "cindy", cindy, "codex-home/config.toml")
	add("dim", "Dim", "dim-color", env("DIMCODE_HOME", ".dimcode-alpha"), "", "dima", "dimcode-alpha")
	add("bub", "Bub", "bub", env("BUB_HOME", ".bub"), "mcp.json")
	add("vibe", "Vibe", "mistral-color", env("VIBE_HOME", ".vibe"), "config.toml")
	add("workbuddy", "WorkBuddy", "workbuddy", env("WORKBUDDY_CONFIG_DIR", ".workbuddy"), "mcp.json")
	add("workbuddy-ai", "WorkBuddy AI", "workbuddy", in(".workbuddy-ai"), "mcp.json")
	add("qoder", "Qoder", "qoder", env("QODER_CONFIG_DIR", ".qoder"), "settings.json")
	add("qoder-cn", "Qoder CN", "qoder", env("QODERCN_CONFIG_DIR", ".qoder-cn"), "settings.json")
	add("alma", "Alma", "alma", filepath.Join(cfg, "alma"), "mcp.json")
	add("juggler", "Juggler", "juggler", env("JUGGLER_CONFIG_DIR", ".juggler"), "mcp.json")
	add("grok", "Grok", "grok", env("GROK_HOME", ".grok"), "config.toml")
	add("kigi", "Kigi", "kigi", env("KIGI_SHARE_DIR", ".kigi"), "config.toml")
	if d := appdir.Getenv("GROK_APP_HOME"); filepath.IsAbs(d) {
		add("grok-app", "Grok App", "grok", filepath.Join(d, "agent-home"), "config.toml")
	}
	add("atomcode", "AtomCode", "atomcode", env("ATOMCODE_HOME", ".atomcode"), "mcp.json")
	add("omo", "omo", "omo", env("OMO_CODING_AGENT_DIR", ".omo/agent"), "mcp.json")
	add("mu", "mu", "mu", env("MU_AGENT_DIR", ".mu/agent"), "mcp.json")
	add("feynman", "Feynman", "feynman", filepath.Join(env("FEYNMAN_HOME", "."), ".feynman", "agent"), "mcp.json")
	add("oi", "oi", "oi", filepath.Join(cfg, "oi"), "mcp.json")
	add("hanako", "Hanako", "hanako", env("HANA_HOME", ".hanako"), "")
	add("zcode", "ZCode", "zcode", in(".zcode"), "cli/config.json")
	add("openclaw", "OpenClaw", "openclaw", env("OPENCLAW_STATE_DIR", ".openclaw"), "openclaw.json")
	return out
}

// KimiDir distinguishes the new Kimi Code layout from the legacy
// client which uses a shared skills directory.
func KimiDir(home string) (dir string, legacy bool) {
	if d := appdir.Getenv("KIMI_CODE_HOME"); filepath.IsAbs(d) {
		return d, false
	}
	dir = filepath.Join(home, ".kimi-code")
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir, false
	}
	if d := appdir.Getenv("KIMI_SHARE_DIR"); filepath.IsAbs(d) {
		return d, true
	}
	old := filepath.Join(home, ".kimi")
	if st, err := os.Stat(old); err == nil && st.IsDir() {
		return old, true
	}
	return dir, false
}

// User-Agent prefixes are used only to label incoming gateway traffic.
var clientUA = map[string][]string{
	"claude": {"claude-cli", "claude-code"}, "codex": {"codex", "acp-extension-codex"},
	"gemini": {"geminicli", "gemini-cli"}, "cursor": {"cursor"},
	"copilot": {"copilot", "github-copilot"}, "opencode": {"opencode"},
	"zed": {"zed"}, "cline": {"cline"}, "qwen": {"qwencode"},
	"dsh": {"deepseek-harness"}, "droid": {"factory-cli"}, "grok": {"grok-pager"},
	"pi": {"pi-"}, "dim": {"dimcode-alpha"}, "commandcode": {"command-code", "commandcode"},
	"hermes": {"hermes-agent"}, "kimi": {"kimicli", "kimi-code-cli"},
	"omp": {"oh-my-pi"}, "minimax-code": {"minimaxcode"}, "hanako": {"hanaagent"},
}

func init() {
	usage.Agents = sync.OnceValue(func() []usage.Known {
		var out []usage.Known
		for _, a := range Clients() {
			out = append(out, usage.Known{ID: a.ID, Name: a.Name, Names: append([]string{a.ID}, a.Aliases...), UA: a.UA})
		}
		return out
	})
}

// dshProfiles are the profiles' patch lists (dsh 0.1.5 on), web's first.
func dshProfiles(dir string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, "profiles", "*", "cordis.patch.yml"))
	var web, rest []string
	for _, f := range files {
		if filepath.Base(filepath.Dir(f)) == "web" {
			web = append(web, f)
		} else {
			rest = append(rest, f)
		}
	}
	return append(web, rest...)
}

// dshFiles are the patch lists magpie writes: every profile's, else
// config.yaml.
func dshFiles(dir string) []string {
	if files := dshProfiles(dir); len(files) > 0 {
		return files
	}
	return []string{filepath.Join(dir, "config.yaml")}
}

// DshPatchFiles are the patch lists of the dsh whose home is dir, as magpie
// writes them: every profile's (web's first), else config.yaml.
func DshPatchFiles(dir string) []string { return dshFiles(dir) }

// CindyFolders are the data folders of both of Cindy's builds, here or not.
func CindyFolders() []string {
	d, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	var out []string
	for _, name := range []string{"Cindy", "CindyGlobal"} {
		out = append(out, filepath.Join(d, name))
	}
	return out
}

// cindyUsed is when Cindy last wrote its database in d (cindy-local-v1.db
// before a sign-in, cindy-<account>.db after, and the -wal and -shm beside
// them), zero when d holds none. That database is what says a build keeps
// its data in d: the global build makes the cn build's folder too, for
// what the two share (shared-system-skills, shared-skill-mutation-locks,
// shared-worktree-recycle-journals: built-in-skill-activation.ts,
// sharedMutationLease.ts and recycleJournal.ts write them under appData's
// Cindy whatever the build), and magpie's own writes there made
// codex-home and pi-agent-home in it.
func cindyUsed(d string) time.Time {
	var at time.Time
	ps, _ := filepath.Glob(filepath.Join(d, "cindy-*.db*"))
	for _, p := range ps {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.ModTime().After(at) {
			at = fi.ModTime()
		}
	}
	return at
}

// CindyData reports whether d is a folder a build of Cindy keeps its data
// in (cindyUsed), not only one it or magpie made files in.
func CindyData(d string) bool { return !cindyUsed(d).IsZero() }
