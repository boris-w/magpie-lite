package library

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/desktopdir"
	"github.com/yetone/magpie/internal/proc"
)

// Target is where a client reads MCP servers and skills.
type Target struct {
	Agent  *agent.Agent
	MCP    *mcpFile
	Skills string // the folder the agent finds skills in
	// SkillsAlso are agents whose skills this one reads as well, as
	// OpenCode reads Claude Code's.
	SkillsAlso []string
	// SameSkills are the other agents whose skills folder is this one's,
	// links followed, and SameMCP those whose MCP file is this one's
	// (twins): Antigravity's app and agy, both in ~/.gemini/config. A
	// skill or server given to one is the other's too, so the library
	// gives it to all or none (twins.go, ggbr on Discord).
	SameSkills []string
	SameMCP    []string
	// MCPVia is the extension the agent reads its MCP servers through, for
	// one that has none of its own.
	MCPVia string
	// Note is what the page says of the agent's instructions file.
	Note string
	// Copy is an agent that gets a copy of each skill, made again when
	// the library's changes, rather than a link: one in a WSL distro whose
	// skills folder is on a Windows drive (wslStored), LiveAgent, one that
	// can't use a link (linkBlind: Antigravity, in WSL too), and on
	// Windows one that skips a junction (skipsJunctions).
	Copy bool
	// Store, for an agent in a WSL distro, is magpie's folder there
	// (wslStoreRel) holding one copy of each skill given to the distro's
	// agents, as magpie opens it: each agent gets a link the distro makes
	// to that copy, as it can't follow one to a Windows folder
	// (wsl_skills.go).
	Store string
	// Desktop are Claude Desktop's skills-plugin folders, one for each
	// account (desktop_skills.go): each gets a copy of the skills and their
	// entries in its manifest.json. Skills is the first one's skills.
	Desktop []string
	// OMB is OpenMausBot's data folder, whose imported-skills store
	// (Skills) takes a copy of each skill with its entry in the store's
	// index (openmausbot_skills.go).
	OMB string
	// Settings is Claude Code's settings.json, whose permissions.deny
	// leaves out the tools of a server turned off (mcp_tools_off.go)
	Settings string
	// Gone is an agent no longer installed here that still has what magpie
	// gave it (held): a sync only takes things out of it, as they are
	// unticked, and gives it nothing.
	Gone bool
	// left, for a Gone agent, are the kinds of what magpie gave it that
	// are still on disk where they were put (goneLeft): a kind whose place
	// the uninstall or the user took away has nothing to take out, so no
	// row lists the agent for it and a sync opens nothing of it
	left goneKinds
	// SharedToo is an agent that reads ~/.agents/skills besides its own
	// folder only from some version on (Pi, omp: sharedSince), with that
	// version here; the others that always do are in readsShared
	SharedToo bool
	// Unreached prevents a sync when a client has an invalid path.
	Unreached error
}

// unreached says whether t's folder can't be opened, and, once in res,
// why.
func (r *Result) unreached(t *Target) bool {
	if t.Unreached == nil {
		return false
	}
	for _, p := range r.Problems {
		if p.Agent == t.Agent.ID && p.What == "path" {
			return true
		}
	}
	r.fail(t.Agent.ID, "path", t.Unreached)
	return true
}

func home() string { h, _ := os.UserHomeDir(); return h }

func claudeDir() string { return appdir.ClaudeDirIn(home()) }

// claudeJSON is where Claude Code keeps its user-wide MCP servers: beside
// its folder, or in it when CLAUDE_CONFIG_DIR moves it.
func claudeJSON() string {
	if d := appdir.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, ".claude.json")
	}
	return filepath.Join(home(), ".claude.json")
}

// codebuddyMCP is the file CodeBuddy Code, its folder dir, reads its
// user-wide MCP servers from (see targetOf).
func codebuddyMCP(dir string) string {
	base := appdir.Getenv("CODEBUDDY_CONFIG_DIR")
	if base == "" {
		base = home()
	}
	return codebuddyMCPIn(dir, base)
}

// codebuddyMCPIn is codebuddyMCP with base as where .codebuddy.json is
// beside: a WSL distro's home for the CodeBuddy Code there.
func codebuddyMCPIn(dir, base string) string {
	all := []string{filepath.Join(dir, ".mcp.json"), filepath.Join(dir, "mcp.json"), filepath.Join(base, ".codebuddy.json")}
	for _, p := range all {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return all[0]
}

func codexDir() string { return appdir.CodexHomeIn(home()) }

// targetOf is where a known agent keeps them, or nil for one magpie can't
// give any of them to.
func targetOf(a *agent.Agent) *Target {
	h := home()
	t := &Target{Agent: a}
	switch a.ID {
	case "claude", "cc-haha":
		d := claudeDir()
		t.MCP = &mcpFile{Path: claudeJSON(), Format: fmtClaude}
		t.Skills = filepath.Join(d, "skills")
		if a.ID == "claude" {
			t.Settings = filepath.Join(d, "settings.json")
		}
	case "codex":
		d := codexDir()
		t.MCP = &mcpFile{Path: filepath.Join(d, "config.toml"), Format: fmtCodex}
		t.Skills = filepath.Join(d, "skills")
	case "gemini":
		d := filepath.Join(h, ".gemini")
		t.MCP = &mcpFile{Path: filepath.Join(d, "settings.json"), Format: fmtGemini}
		t.Skills = filepath.Join(d, "skills")
	case "agy", "antigravity":
		// Antigravity — the app and agy alike — reads its user-wide
		// customizations from ~/.gemini/config: GEMINI.md there (as well as
		// Gemini CLI's ~/.gemini/GEMINI.md), mcp_config.json and skills
		// (antigravity.google/docs/rules, /mcp, /skills; agy 1.2's `mcp
		// add` writes that file); agy 1.2 reads no mcp_config.json from the
		// IDE's older ~/.gemini/antigravity.
		d := filepath.Join(h, ".gemini", "config")
		t.MCP = &mcpFile{Path: filepath.Join(d, "mcp_config.json"), Format: fmtAntigravity}
		t.Skills = filepath.Join(d, "skills")
		t.Copy = skipsLinks(a.ID)

	case "opencode", "deveco":
		// DevEco Code is OpenCode's fork and reads as it does: AGENTS.md
		// in its config folder, else Claude Code's CLAUDE.md, skills there
		// and under ~/.claude and ~/.agents (packages/opencode/src/session
		// /instruction.ts, skill/index.ts)
		d := filepath.Dir(a.Path)
		t.Note = "opencode-claude"
		t.MCP = &mcpFile{Path: a.Path, Format: fmtOpenCode}
		t.Skills = filepath.Join(d, "skills")
		t.SkillsAlso = []string{"claude"}
	case "mimocode":
		// MiMo Code is OpenCode's config shape; it reads Claude Code's
		// CLAUDE.md but its own skills only (a flag opens .claude's), so the
		// shared skills go into its own folder, not Claude Code's.
		d := filepath.Dir(a.Path)
		t.MCP = &mcpFile{Path: a.Path, Format: fmtOpenCode}
		t.Skills = filepath.Join(d, "skills")
	case "pi":
		t.MCP, t.MCPVia = piMCP(h, a.Dir)
		t.Skills = filepath.Join(a.Dir, "skills")
	case "omp":
		// ~/.omp/agent, or where omp's variables move it (agent.ompDir)
		setOmpTarget(t, a)
	case "goose":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtGoose}
		// Goose finds skills in ~/.agents/skills first, its docs say
		t.Skills = sharedSkillsDir()
	case "cursor":
		// Cursor keeps the user's own rules in its settings (Customize ›
		// Rules), in no file. Its agent, the CLI's and the editor's alike
		// (loadRulesFromDirAndAncestors in cursor-agent 2026.11.05 and
		// Cursor 3.12.6's agent-exec), reads .cursor/rules/**/*.mdc in the
		// project and in every folder above it, the home folder too, so an
		// always-applied rule in ~/.cursor/rules reaches every project in
		// the home folder, and none outside it (WaiooT on X; a real
		// cursor-agent run in a sandbox HOME sent it for ~/proj and not
		// for /other/proj). magpie's is a file of its own there: the
		// user's rules beside it are never opened.
		d := filepath.Join(h, ".cursor")
		t.MCP = &mcpFile{Path: filepath.Join(d, "mcp.json"), Format: fmtCursor}
		t.Skills = filepath.Join(d, "skills")
	case "copilot":
		d := appdir.Getenv("COPILOT_HOME")
		if d == "" {
			d = filepath.Join(h, ".copilot")
		}
		t.MCP = &mcpFile{Path: filepath.Join(d, "mcp-config.json"), Format: fmtCopilot}
		t.Skills = filepath.Join(d, "skills")
	case "crush":
		// Crush reads CRUSH.md from its config folder, ~/.config/crush on
		// Windows too since Crush 0.14; the crush.json magpie edits there is
		// %LOCALAPPDATA%\crush's, where Crush keeps its own picks and reads
		// skills but no CRUSH.md
		cfg := appdir.Getenv("XDG_CONFIG_HOME")
		if cfg == "" {
			cfg = filepath.Join(h, ".config")
		}
		t.MCP = &mcpFile{Path: a.Path, Format: fmtCrush}
		t.Skills = filepath.Join(filepath.Dir(a.Path), "skills")
		t.SkillsAlso = []string{"claude"}
		t.Copy = skipsJunctions(a.ID)
	case "kimi":
		// Kimi Code reads one user-wide folder of each kind, the first there
		// is: ~/.kimi/skills, ~/.claude/skills, ~/.codex/skills — so one of
		// its own would hide Claude Code's from it — and ~/.config/agents/
		// skills, ~/.agents/skills (kimi_cli/skill), wherever KIMI_SHARE_DIR
		// is; before its 1.x brand/generic split, only the first of all five.
		// The new Kimi Code (2.x) reads its own folder of skills
		// ($KIMI_CODE_HOME/skills, else ~/.kimi-code/skills, docs/
		// customization/skills.md "Skill Locations") and ~/.agents/skills:
		// its skills go into its own, for one in the shared folder reaches
		// every reader of it whatever the library ticks (#4379).
		//
		// Its MCP servers are the mcp.json in its folder, which the old
		// kimi-cli (fastmcp's MCPConfig) and the new Kimi Code read alike.
		t.MCP = &mcpFile{Path: filepath.Join(a.Dir, "mcp.json"), Format: fmtKimi}
		if _, legacy := agent.KimiDir(h); !legacy {
			t.Skills = filepath.Join(a.Dir, "skills")
		} else if d := filepath.Join(h, ".config", "agents", "skills"); isDir(d) {
			t.Skills = d
		} else {
			t.Skills = sharedSkillsDir()
		}
	case "alma":
		t.Skills = filepath.Join(h, ".config", "alma", "skills")
		t.MCP = &mcpFile{Path: filepath.Join(h, ".config", "alma", "mcp.json"), Format: fmtAlma}
		t.SkillsAlso = []string{"claude", "codex"}
	case "dim":
		t.Skills = sharedSkillsDir()
	case "openmausbot":
		t.OMB = a.Dir
		t.Skills = filepath.Join(a.Dir, "imported-skills")
		t.Copy = true
	case "claude-science":
		scienceTarget(t, h, a.Dir, nil)
	case "pi-desktop":
		if d, err := piDesktopAgentsDir(h); err == nil {
			t.MCP = &mcpFile{Path: filepath.Join(d, "servers"), Format: fmtPIDesktop}
			t.Skills = filepath.Join(d, "skills")
		}
	case "liveagent":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtLiveAgent}
		t.Skills = filepath.Join(a.Dir, "skills")
		t.Copy = true
	case "cindy":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtCodex}
		t.Skills = sharedSkillsDir()
	case "dsh", "ds-bot":
		files := agent.DshPatchFiles(a.Dir)
		t.MCP = &mcpFile{Path: files[0], Also: files[1:], Format: fmtDsh}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "bub":
		t.Skills = sharedSkillsDir()
		t.MCP = &mcpFile{Path: a.Path, Format: fmtKimi}
	case "vibe", "hanako":
		t.Skills = filepath.Join(a.Dir, "skills")
	case "workbuddy", "workbuddy-ai":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtClaude, NoCallKey: true}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "qoder", "qoder-cn":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtOmp}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "juggler":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtJuggler}
		t.Skills = filepath.Join(a.Dir, "skills")
		t.Copy = takesCopies(a.ID)
	case "grok", "kigi", "grok-app":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtGrok}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "atomcode":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtOmp, Call: &atomCallKey}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "omo", "mu", "feynman":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtPiNative}
		if a.ID == "omo" {
			t.MCP.Call = &omoCallKey
		}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "oi":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtOi, Key: oiMCPKey(a.Path)}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "zcode":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtZCode}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "openclaw":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtOpenClaw}
	case "hermes":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtHermes}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "minimax-code":
		// MiniMax Code loads the skills in its data folder (a.Dir,
		// appdir.MiniMaxDirIn: $MINIMAX_DATA_DIR, the folder its desktop app
		// moved it to, else ~/.minimax)
		t.Skills = filepath.Join(a.Dir, "skills")
		// and the servers you define yourself from mcp.json there, the CLI
		// and the desktop app alike (@minimax-ai/code 0.8.8's chunks:
		// McpStore's filePath is <dataDir>/mcp.json). The desktop app
		// writes each under mcpServers as Claude Code's shape (type, url,
		// headers, command, args, env) plus enabled, configured and builtin,
		// which stay the user's; timeout is a tool call's, in ms. It
		// expands no ${NAME} anywhere in an entry (a command's env is its
		// own, filtered of keys and tokens, with the entry's on top)
		t.MCP = &mcpFile{Path: filepath.Join(a.Dir, "mcp.json"), Format: fmtClaude, Literal: true}
	case "devin":
		// Devin reads its user-wide MCP servers from mcp_config.json
		// beside its config.json (devin mcp add --scope user)
		t.MCP = &mcpFile{Path: filepath.Join(a.Dir, "mcp_config.json"), Format: fmtDevin}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "droid":
		// Droid's user-wide servers are ~/.factory/mcp.json's mcpServers,
		// type stdio, http or sse as Claude Code's (docs.factory.ai/cli/
		// configuration/mcp); its personal instructions are ~/.factory/
		// AGENTS.md, which project files override (cli/configuration/agents-md)
		t.MCP = &mcpFile{Path: filepath.Join(a.Dir, "mcp.json"), Format: fmtClaude, NoCmdRefs: true}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "cline":
		// Cline's CLI reads its MCP servers from settings/
		// cline_mcp_settings.json beside providers.json, or
		// $CLINE_MCP_SETTINGS_PATH (@cline/shared's storage)
		p := appdir.Getenv("CLINE_MCP_SETTINGS_PATH")
		if p == "" {
			p = filepath.Join(filepath.Dir(a.Path), "cline_mcp_settings.json")
		}
		t.MCP = &mcpFile{Path: p, Format: fmtCline}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "commandcode":
		// Command Code reads ~/.commandcode/mcp.json (getUserMcpConfigPath)
		t.MCP = &mcpFile{Path: filepath.Join(a.Dir, "mcp.json"), Format: fmtCommandCode}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "codebuddy":
		// CodeBuddy Code's user-wide servers are in the first of
		// .mcp.json, mcp.json (in its folder) and .codebuddy.json (beside
		// it, or in $CODEBUDDY_CONFIG_DIR) that is there, else the first,
		// as it reads them and `codebuddy mcp add -s user` writes them
		// (PathUtils.resolveMcpFilePath, @tencent-ai/codebuddy-code
		// 2.162.0); mcpServers as Claude Code's, and no approval for a
		// user's server (isAllowed asks only of a project's). Its skills
		// are in skills/ in its folder (getHomeSkillsDir) (#1266).
		t.MCP = &mcpFile{Path: codebuddyMCP(a.Dir), Format: fmtClaude, NoCallKey: true}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "qwen":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtQwen}
		t.Skills = filepath.Join(a.Dir, "skills")
	case "zed":
		// Zed reads its MCP servers from context_servers in the settings.json
		// magpie sets its model in (~/.config/zed, $XDG_CONFIG_HOME/zed,
		// %APPDATA%\Zed or $MAGPIE_ZED_CONFIG_DIR: agent.zed), and reloads
		// the file as it changes (crates/settings_content/src/project.rs
		// ProjectSettingsContent.context_servers, zed-industries/zed
		// 2c99f547; lc on Discord)
		t.MCP = &mcpFile{Path: a.Path, Format: fmtZed}
	case "kiro-cli":
		// Kiro CLI — and the Kiro IDE, which reads the same files — finds
		// its global skills in ~/.kiro/skills, its user-wide MCP servers
		// in ~/.kiro/settings/mcp.json, mcpServers of command/args/env or
		// url/headers that hot-reloads, and ~/.kiro/steering/AGENTS.md of
		// its global steering, always included (kiro.dev/docs/skills,
		// /docs/mcp/configuration, /docs/steering; #4769). The app is
		// found by the kiro-cli program alone (apps): ~/.kiro is Kiro
		// Crew's and the Kiro IDE's too
		d := filepath.Join(h, ".kiro")
		t.MCP = &mcpFile{Path: filepath.Join(d, "settings", "mcp.json"), Format: fmtKiro}
		t.Skills = filepath.Join(d, "skills")
	case "trae-cn":
		// TRAE CN 2.3.105403 reads its skills from <home>/<dataFolderName>/
		// skills, ~/.trae-cn/skills (docs.trae.cn/ide_skills), and the
		// mcpServers of mcp.json in its userData's User folder, with a JSONC
		// parser and a watch on the file (apps). Its skills are found by a
		// loader in its Rust agent (libai_agent) that nothing shows
		// following a link, so it gets copies (takesCopies)
		t.MCP = &mcpFile{Path: a.Path, Format: fmtTrae}
		t.Skills = filepath.Join(h, ".trae-cn", "skills")
		t.Copy = takesCopies(a.ID)
	case "claude-desktop":
		t.MCP = &mcpFile{Path: a.Path, Format: fmtDesktop, Managed: agent.DesktopProfiles(h)}
		dirs := []string{a.Dir}
		for _, set := range desktopdir.Sets(desktopdir.OS, h, os.Getenv) {
			dirs = append(dirs, set.Data, set.ThreeP)
			if set.ThreeP != "" && isDir(set.ThreeP) {
				p := filepath.Join(set.ThreeP, "claude_desktop_config.json")
				if p != a.Path && !slices.Contains(t.MCP.Also, p) {
					t.MCP.Also = append(t.MCP.Also, p)
				}
			}
		}
		if t.Desktop = desktopSkillRootsIn(dirs); len(t.Desktop) > 0 {
			t.Skills = filepath.Join(t.Desktop[0], "skills")
		}
	default:
		return nil
	}
	return t
}

func setOmpTarget(t *Target, a *agent.Agent) {
	d := a.Dir
	// omp reads mcpServers from its agent folder's mcp.json
	// (discovery/builtin.ts), type choosing the transport
	t.MCP = &mcpFile{Path: filepath.Join(d, "mcp.json"), Format: fmtOmp}
	t.Skills = filepath.Join(d, "skills")

}

// apps are what the library can give MCP servers to that aren't agents
// magpie sets up: known by the folder they keep their settings in
// (Claude Desktop; on Windows by its program, agent.DesktopApp), or by
// their program alone (Kiro CLI).
func apps() []*agent.Agent {
	d := desktopdir.Here()
	dir := d.Data
	if !isDir(dir) && isDir(d.ThreeP) {
		dir = d.ThreeP
	}
	var out []*agent.Agent
	if dir != "" {
		out = append(out, &agent.Agent{ID: "claude-desktop", Name: "Claude Desktop", Icon: "claude-color", Dir: dir, Path: filepath.Join(dir, "claude_desktop_config.json")})
	}
	if d, err := os.UserConfigDir(); err == nil {
		dir := filepath.Join(d, "Trae CN")
		out = append(out, &agent.Agent{ID: "trae-cn", Name: "TRAE CN", Icon: "trae", Dir: dir, Path: filepath.Join(dir, "User", "mcp.json")})
	}
	return out
}

// Targets lists clients with a usable configuration directory.
func Targets() []*Target {
	out, _ := knownTargets()
	return out
}

var detectAgents = agent.LibraryClients

func here(a *agent.Agent) (ok, known bool) { return a.DetectedAnswer() }

// Clients whose directories could not be inspected must not be reaped.
func knownTargets() (out []*Target, unknown []string) {
	proc.Steady(func() { out, unknown = targetsLooked() })
	return out, unknown
}

func targetsLooked() ([]*Target, []string) {
	var out []*Target
	var unknown []string
	for _, a := range append(detectAgents(), apps()...) {
		if ok, known := here(a); !ok {
			if !known {
				unknown = append(unknown, a.Name)
			}
			continue
		}
		if t := targetOf(a); t != nil && (t.MCP != nil || t.Skills != "") {
			out = append(out, t)
		}
	}
	readsWith(out)
	sameWith(out)
	return out, unknown
}

// held are the agents not among have (Targets) — uninstalled, or gone for
// their CLI — that the library still gives something, or that hold a skill,
// server or hook magpie put there: each is listed on the rows of what it
// has, for that to be unticked and taken out of it, and on no other row
// (@jiahao_jayden on X: an agent that isn't installed was on every row). A
// sync gives them nothing new (Gone).
func (l *Library) held(have []*Target) []*Target {
	in := map[string]bool{}
	for _, t := range have {
		in[t.Agent.ID] = true
	}
	// what magpie wrote here, not a tick: one a synced library brought from
	// another computer for an agent this one never had is nothing to take
	// out of it, and listed on every row of the servers and skills ticked
	// for it (izhidigua on X: MCP listed the Claude family and Pi, which
	// aren't installed, and Skills didn't)
	has := func(id string) bool {
		a := l.Applied[id]
		return a != nil && (len(a.Skills) > 0 || len(a.MCP) > 0 || a.Router || len(a.RouterRules) > 0)
	}
	var out []*Target
	for _, a := range append(apps(), detectAgents()...) {
		if in[a.ID] || !has(a.ID) {
			continue
		}
		in[a.ID] = true
		if t := targetOf(a); t != nil && t.open() {
			// what it was given is still where magpie put it: an
			// uninstall that took the agent's folders with it took
			// magpie's things too, and the agent holds nothing (windy on
			// Discord: uninstalled agents with their folders deleted
			// stayed on every skill's row)
			t.left = goneLeft(t, l.Applied[a.ID])
			if !t.left.any() {
				continue
			}
			t.Gone = true
			out = append(out, t)
		}
	}
	return out
}

// goneKinds are the kinds of what magpie gave an agent no longer
// installed here that it still holds.
type goneKinds struct{ skills, mcp bool }

func (k goneKinds) any() bool { return k.skills || k.mcp }

// names are k's kinds as AgentView.Holds says them.
func (k goneKinds) names() []string {
	var out []string
	for _, n := range []struct {
		on   bool
		name string
	}{{k.skills, "skills"}, {k.mcp, "mcp"}} {
		if n.on {
			out = append(out, n.name)
		}
	}
	return out
}

// goneLeft is which of what a records as given to t (an agent not
// installed here) are still on disk: its skills folder (or Claude
// Desktop's skills plugins, OpenMausBot's store, and the settings.json
// holding the skill router's rules), its MCP file, the
// file its hooks are in and the one its variables are in. Only a place
// known to be gone holds nothing: a look that fails for another reason
// is unknown, and the agent is listed for it still (leftAt).
func goneLeft(t *Target, a *Applied) goneKinds {
	var k goneKinds
	if a == nil {
		return k
	}
	if len(a.Skills) > 0 || a.Router {
		k.skills = leftAt(t.Skills) || leftAt(t.OMB) || slices.ContainsFunc(t.Desktop, leftAt)
	}
	// the router's rules in Claude Code's settings.json go with its skills
	if len(a.RouterRules) > 0 && leftAt(t.Settings) {
		k.skills = true
	}
	if len(a.MCP) > 0 {
		k.mcp = t.MCP != nil && leftAt(t.MCP.Path)
	}
	return k
}

// leftAt is whether p is on disk, or may be: only a look that says it
// isn't there (not exist) is an answer of "gone".
func leftAt(p string) bool {
	if p == "" {
		return false
	}
	_, err := os.Lstat(p)
	return !errors.Is(err, fs.ErrNotExist)
}

// junctionBlind are the agents that, on Windows, skip a junction in a
// skills folder while they take a folder or a symlink there: Go programs
// whose walk keeps an entry only when it IsDir or is a ModeSymlink, and Go
// from 1.23 lists a junction as neither but ModeIrregular. Antigravity,
// the app and agy alike (customizations' discoverInSubDirsFiltered, #5107,
// #6610), and Crush (internal/skills on fastwalk with Follow, which follows
// only a ModeSymlink). magpie's link on Windows is a junction when the
// user may not make a symlink (dirLink, #973), so these get copies there:
// GetAllSkills of Antigravity 2.30's language server and Crush 0.101's
// prompt list a skill in a folder or behind a symlink, and not one behind
// a junction.
var junctionBlind = []string{"agy", "antigravity", "crush"}

// linkOS is the system magpie's links are made on, runtime.GOOS but in a
// test.
var linkOS = runtime.GOOS

// skipsJunctions is whether the agent skips magpie's links in its skills
// folders on this system (junctionBlind).
func skipsJunctions(id string) bool {
	return linkOS == "windows" && slices.Contains(junctionBlind, id)
}

// linkBlind are the agents that can't use a skill magpie gives them
// through a link, on every system, and use a real folder in its place.
// agy 1.5.14 on macOS lists a copied <project>/.agents/skills/<skill> and
// not the symlink to the library's (#7506, jinpwng on X; agy --print
// /skills, with a control repository listing none). agy 1.5.29 and 1.5.30
// on macOS list a skill behind a symlink in ~/.gemini/config/skills, but
// refuse a read_file of its SKILL.md through that link ("Matches hardcoded
// system protection boundary rule", no prompt, no rule over it), the
// router's and a skill's alike, wherever the link leads: ~/Documents too.
// The same file asked for at its real path is read, and so is a real file
// in ~/.gemini/config (#9867, kanshenmekanbiu on X; Linon419's table on
// magpie 0.1.6343). The app reads skills through the same customizations
// walk as agy, from the same folder (junctionBlind), so it is taken
// alike.
var linkBlind = []string{"agy", "antigravity"}

// skipsLinks is whether the agent is given copies of its skills rather
// than magpie's links, in its own folder and a project's, on this system:
// one that can't use a link (linkBlind) or, on Windows, skips a junction
// (skipsJunctions).
func skipsLinks(id string) bool {
	return skipsJunctions(id) || slices.Contains(linkBlind, id)
}

// projectCopies is whether the agent is given a copy in a project's
// skills folder rather than magpie's link.
func projectCopies(id string) bool {
	return skipsLinks(id) || takesCopies(id)
}

// sharedCopies is whether magpie's entries in ~/.agents/skills are copies
// rather than links: an agent that reads that folder (from agy 1.5.16 and
// the app 2.36.0, agySharedSince) can't use a link there (linkBlind).
// Every other reader of the folder takes a real folder as well, and the
// agy that reads it is given no entry of its own beside it, which it
// would list as a second skill by the name (#8390).
func sharedCopies(all []*Target) bool {
	return slices.ContainsFunc(all, func(t *Target) bool {
		return !t.Gone && t.readsSharedDir() && slices.Contains(linkBlind, baseID(t))
	})
}

// takesCopies is whether the agent is given copies of its skills, in its
// own folder and a project's, on every system: TRAE CN's skills are read
// by its Rust agent (modules/ai-agent, 2.3.105403), which can't be seen
// to follow a link, so it gets real folders rather than links it may
// skip. Juggler skips one (targetOf's juggler).
func takesCopies(id string) bool { return id == "trae-cn" || id == "juggler" }

// readsShared are the agents that read ~/.agents/skills as well as their
// own folder (each one's docs or source): Kimi Code's own is
// ~/.kimi-code/skills besides it (#4379). OmO's engine, senpi, a fork of
// Pi from after Pi 0.54 (its oldest on npm is 0.74.0), reads it as Pi
// does (core/package-manager.js, userAgentsSkillsDir, @code-yeongyu/senpi
// 2026.5.13). ZCode reads it beside ~/.zcode/skills (#4987). mu is Pi
// 1.4.0 (core/package-manager.ts, qybaihe/mu b71cd18), Feynman's bundled
// Pi 1.7.0 too (core/package-manager.js). oi reads it
// before its own folder, a skill there by a name in both giving way
// (src/skills.zig, egoist/oi 83bb6e91).
var readsShared = []string{"codex", "gemini", "opencode", "deveco", "crush", "dsh", "ds-bot", "commandcode", "devin", "droid", "cline", "grok", "kigi", "grok-app", "fx", "alma", "kimi", "omo", "zcode", "mu", "feynman", "oi"}

// ownFolderToo are the readers of ~/.agents/skills that are read by
// something else too that reads their own folder alone, so each library
// skill they have through the shared folder is linked in their own as
// well. Codex: the ChatGPT app (26.1117.41037) registers only
// $CODEX_HOME/skills and its plugins' folders as the skill roots of its
// local Work executor (readCapabilityRoots, "codex-home-skills", in its
// app.asar), so a ChatGPT chat in Work finds no skill kept only in
// ~/.agents/skills (Young on Discord). Codex's own sessions (codex
// 0.171.0-alpha.13 in that app, 0.172.0) read both and list a skill
// reached by both once, by its real path.
func ownFolderToo(id string) bool { return id == "codex" }

// readsSharedDir is whether the agent reads ~/.agents/skills besides its
// own folder, so a skill kept there reaches it whatever is ticked.
// indexed is an agent whose skills are listed in a file of its own
// besides their folders (Claude Desktop's manifest, OpenMausBot's index):
// each is given a copy by a sync of its own, and its folder's skills
// that magpie didn't put there are its own, kept there.
func (t *Target) indexed() bool { return t.Desktop != nil || t.OMB != "" }

func (t *Target) readsSharedDir() bool {
	return t.SharedToo || slices.Contains(readsShared, t.Agent.ID)
}

// readsWith adds to each agent's SkillsAlso the agents whose folder it
// reads skills from too: one that is the very same folder (Kimi Code's,
// Goose's and Cindy's, all ~/.agents/skills), or ~/.agents/skills for one
// that reads it besides its own — a skill magpie gives there once, for
// any of them, every one of them has.
func readsWith(ts []*Target) {
	real := make([]string, len(ts))
	for i, t := range ts {
		if t.Skills != "" {
			real[i] = realDir(t.Skills)
		}
	}
	shared := realDir(sharedSkillsDir())
	for i, t := range ts {
		for j, o := range ts {
			if i == j || real[i] == "" || real[j] == "" || slices.Contains(t.SkillsAlso, o.Agent.ID) {
				continue
			}
			if real[j] == real[i] || real[j] == shared && t.readsSharedDir() {
				t.SkillsAlso = append(t.SkillsAlso, o.Agent.ID)
			}
		}
	}
}

// open leaves out of the target each place a file stands where a folder
// of it would be — another tool's ~/.dsh or ~/.gemini: nothing can be
// written there, and the agent isn't reading anything from it — and says
// whether any place is left.
func (t *Target) open() bool {
	if t.MCP != nil && slices.ContainsFunc(t.MCP.files(), func(p string) bool { return agent.Taken(filepath.Dir(p)) }) {
		t.MCP, t.MCPVia = nil, ""
	}
	if t.Skills != "" && agent.Taken(t.Skills) {
		t.Skills, t.SkillsAlso = "", nil
	}
	return t.MCP != nil || t.Skills != ""
}

func targetByID(id string) *Target {
	for _, t := range Targets() {
		if t.Agent.ID == id {
			return t
		}
	}
	return nil
}

// Takes is the id of the agent q names (its id, an alias, its name) when
// the library can give it kind — "instructions", "mcp" or "skills" — or
// why not: an agent it has no place for isn't recorded as getting it and
// then given nothing.
func Takes(q, kind string) (string, error) {
	a, err := agent.FindIn(append(apps(), detectAgents()...), q)
	if err != nil {
		return "", err
	}
	if ok, _ := here(a); !ok && (a.ID == "trae-cn" || a.ID == "kiro-cli") {
		return "", fmt.Errorf("%s isn't installed", a.Name)
	}
	t := targetOf(a)
	if t != nil && (kind == "skills" && t.Skills != "" || kind == "mcp" && t.MCP != nil) {
		return a.ID, nil
	}
	return "", fmt.Errorf("%s has no location for %s", a.Name, kind)
}

// scienceTarget gives t Claude Science's skills and servers for the home
// folder h, as the daemon there finds them (sciencePlaces). While where
// they are can't be told, nothing is written and each sync says why, at
// the places it has with no config.toml, for the agent to be listed.
func scienceTarget(t *Target, h, dir string, linux func(string) string) {
	skills, mcp, err := sciencePlaces(h, dir, linux)
	if err != nil {
		t.Unreached = err
		skills, mcp = filepath.Join(dir, "skills"), filepath.Join(dir, "mcp", scienceMCP)
	}
	t.MCP = &mcpFile{Path: mcp, Format: fmtScience}
	t.Skills = skills
	t.Copy = true
}
