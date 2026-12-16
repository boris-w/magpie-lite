// Package library manages MCP servers, skills and client assignments.
// It edits selected entries in each client's format and tracks its own writes.
package library

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/yetone/magpie/internal/capre"
	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/filememo"
	"github.com/yetone/magpie/internal/settings"
)

// Library is library.json: what magpie keeps, and which agents get it.
type Library struct {
	MCP    []*Server `json:"mcp"`
	Skills []*Skill  `json:"skills"`
	// Projects are folders whose agents get some of the skills there
	Projects []*Project `json:"projects,omitempty"`
	// Applied is what magpie wrote into each agent, so that what it takes
	// away is only ever its own.
	Applied map[string]*Applied `json:"applied,omitempty"`
	// Icons are the icons of the servers added from the market, by what
	// each runs, for the page to show them by
	Icons map[string]string `json:"icons,omitempty"`
	// SkillGroups are the groups the user made of some skills on the
	// page, each shown as a group of its own (#791)
	SkillGroups []*SkillGroup `json:"skillGroups,omitempty"`
	// CopySkills gives the agents copies of their skills rather than links
	// to the library's, and SkillHow is an agent's own way over it, link or
	// copy (#896, skill_how.go)
	CopySkills bool              `json:"copySkills,omitempty"`
	SkillHow   map[string]string `json:"skillHow,omitempty"`
	// SharedSkills puts every skill on here in ~/.agents/skills too, as
	// magpie's link to the library's folder, for every agent and tool
	// that reads it (usrname1833, skills_shared.go). This computer's
	// own: Collect doesn't carry it
	SharedSkills bool `json:"sharedSkills,omitempty"`
	// AutoUpdateSkills fetches again by itself each skill its GitHub or
	// git repository has changed (0xYaCo on X, skill_autoupdate.go). This
	// computer's own: Collect doesn't carry it
	AutoUpdateSkills bool `json:"autoUpdateSkills,omitempty"`
	// SkillOwnWay is how an agent's own skill by a library skill's name
	// is settled: OwnKeep, OwnLibrary, or OwnAsk ("" until the user
	// chooses; #9872, skill_ownway.go). This computer's own: Collect
	// doesn't carry it
	SkillOwnWay string `json:"skillOwnWay,omitempty"`
	// MCPHub gives each agent that can reach it magpie's one MCP server,
	// which hands each call on to the library's servers ticked for it, in
	// place of their own entries (#2679, mcp_hub.go)
	MCPHub bool `json:"mcpHub,omitempty"`
	// RemoteAgents are the agents not on this computer that connected to
	// the router at their own address from another one (remote_agents.go):
	// a magpie in Docker has none of its own. This computer's own:
	// Collect doesn't carry it
	RemoteAgents []string `json:"remoteAgents,omitempty"`
	// RemoteSeen is when each of RemoteAgents last connected, RFC 3339
	// (remote_agents.go): one not seen for remoteFor is no longer
	// listed. A string, so a stamp that can't be read is one value
	// unknown, not a library that can't be. This computer's own
	RemoteSeen map[string]string `json:"remoteSeen,omitempty"`
	// SkillRouter gives each agent that can take it magpie's one skill,
	// magpie-skills, listing the library's skills ticked for it, in place
	// of a link of each (skill_router.go). This computer's own: Collect
	// doesn't carry it
	SkillRouter bool `json:"skillRouter,omitempty"`
	// SkillRouterName is the name the user gave that one skill in place
	// of magpie-skills (qingnianxiaozhe on X: skills-hub); "" for
	// RouterSkill. This computer's own, as the switch is
	SkillRouterName string `json:"skillRouterName,omitempty"`
	// BridgesOffered are the Remote magpies (provider ids) whose MCP
	// router was given a server, for one the user removed not to come
	// back (bridge_mcp.go)
	BridgesOffered []string `json:"bridgesOffered,omitempty"`
	// BridgesOn are the Remote magpies (provider ids) the user asked to
	// give their router a server, in the editor's switch (bridge_mcp.go)
	BridgesOn []string `json:"bridgesOn,omitempty"`
	// SeenSkills are, by repository and ref ("owner/repo@ref", or a git
	// address and ref), or by a folder the user added ("folder:<path>"),
	// the folders of skills there the page has offered: picked or not at
	// install, or set aside after a check. A check offers only the others
	// as new (skillnew.go).
	SeenSkills map[string][]string `json:"seenSkills,omitempty"`
	// WholeDirs are, by SeenSkills' keys, the folders there the user took
	// whole: two or more of a folder's skills picked in one install from
	// the picker, which left none of it out (tookWhole). An update takes
	// in by itself the skills such a folder adds later (takesAll).
	// Separate installs that come to cover a folder, the market's one
	// skill at a time among them, never make one (#9244). This computer's
	// own, as SeenSkills is.
	WholeDirs map[string][]string `json:"wholeDirs,omitempty"`
	// FoundLeft are the skills found in the agents that the user left
	// where they are when the page offered to take them over: not offered
	// as new again (skill_takeover.go). This computer's own: Collect
	// doesn't carry it
	FoundLeft []string `json:"foundLeft,omitempty"`
	// FoundSkip are the agents the user left out of finding skills in the
	// agents (foundSkills, windy on Discord): none of their skills is
	// listed under the agents' own or offered to take over. None by
	// default. This computer's own, as FoundLeft is
	FoundSkip []string `json:"foundSkip,omitempty"`
	// kept is where a change put what it kept aside before the sync, for
	// the sync to keep the agents' files beside it
	kept *backups
	// hashes are the library's skills' hashes as this change read them
	// (libHash); one taken from an agent's edit is read again
	hashes map[string]string
	// specNames are the names skills are given under in an agent that
	// takes only the spec's (agentNames), read once for a change
	specNames map[string]string
	// untouched are the agents' copies takeEdits found unchanged since
	// magpie made them, for the sync not to look through them again
	untouched map[string]bool
	// blockedSkills are copies takeEdits couldn't scan, kept in place for
	// this sync rather than replaced or removed. Keys are physical paths.
	blockedSkills map[string]bool
	// stored are the skills this sync made sure of in a WSL distro's
	// store, by path (storeSkill), with what went wrong
	stored map[string]error
	// olds are the old copies of skills found in each folder this
	// change looked in, by skill (skills_old.go)
	olds map[string]map[string][]string
	// from is the file it was read from, and save writes there: a sync or
	// a read holds what it read through slow work (an agent's files in
	// WSL, a remote magpie that doesn't answer), and with the file named
	// again at the save, one begun before the folder of magpie's files
	// changed wrote its library over the new folder's (#8960)
	from string
}

// Applied is what magpie last wrote into one agent.
type Applied struct {
	MCP []string `json:"mcp,omitempty"`
	// Managed are the servers magpie put in Claude Desktop's profile's
	// managedMcpServers (desktop_managed.go): an entry by another name
	// there is the user's
	Managed []string `json:"managed,omitempty"`
	Skills  []string `json:"skills,omitempty"`
	// ToolsOff are, for each server, the tools magpie put in the list its
	// entry has of those the agent leaves out; ToolRules the rules beside
	// the servers magpie added to leave tools out (Claude Code's deny
	// rules, OpenCode's tools keys). Neither holds one the user had.
	ToolsOff  map[string][]string `json:"toolsOff,omitempty"`
	ToolRules []string            `json:"toolRules,omitempty"`
	// Startup is, for each server, the startup timeout magpie wrote in its
	// entry (Codex's startup_timeout_sec): one there other than this is
	// the user's
	Startup map[string]float64 `json:"startup,omitempty"`
	// Calls is, for each server, the tool timeout magpie wrote in its
	// entry, in the entry's unit (callKeys): one there other than this is
	// the user's
	Calls map[string]float64 `json:"calls,omitempty"`
	// Picked are the skills magpie picked in the agent's own list of
	// those it uses (LiveAgent's skills-settings.json, liveagent.go): one
	// the user unpicked since stays unpicked
	Picked []string `json:"picked,omitempty"`
	// Router: magpie put the skill router's entry, magpie-skills or the
	// name the user gave it (routerName), in the agent's skills folder
	Router bool `json:"router,omitempty"`
	// RouterUnnamed is how many of the skills the router lists its
	// description had no room to name (routerDesc): the agent finds them
	// only in its SKILL.md
	RouterUnnamed int `json:"routerUnnamed,omitempty"`
	// RouterRules are the rules magpie put in Claude Code's
	// permissions.allow so it reads a listed skill without asking.
	RouterRules []string `json:"routerRules,omitempty"`
	// RouterCommands are the slash commands magpie wrote for the skills
	// the router lists (routerCommands), kept as Commands are
	RouterCommands []RouterFile `json:"routerCommands,omitempty"`
}

// empty is whether a holds nothing magpie wrote: a sync that only looked
// at an agent — its hooks, its subagents, its MCP file, with nothing of
// the library's to give it — makes no record, and a save drops the entry
// it looked at the agent through (#4247).
func (a *Applied) empty() bool {
	return len(a.MCP) == 0 && len(a.Managed) == 0 && len(a.Skills) == 0 &&
		len(a.ToolsOff) == 0 && len(a.ToolRules) == 0 && len(a.Startup) == 0 && len(a.Calls) == 0 && len(a.Picked) == 0 && !a.Router && len(a.RouterRules) == 0 && len(a.RouterCommands) == 0
}

var mu lock // one change at a time, from the page or the CLI's process

// WithClientFiles serializes a model connection with the Library's edits
// to the same settings.json and config.toml. fn must not call Library APIs.
func WithClientFiles(fn func() error) error {
	mu.Lock()
	defer mu.Unlock()
	return fn()
}

// savedMu guards only the saved bytes, so the gateway can read them while
// a sync holds mu to write an agent's files, including slow WSL folders
var savedMu sync.RWMutex

// lock is a mutex that counts the times it was taken, for Sync to tell
// whether anything held it between two of its steps.
type lock struct {
	sync.Mutex
	held uint64
}

func (m *lock) Lock() {
	m.Mutex.Lock()
	m.held++
}

// Dir is where the library's own files are: the instructions and the skills.
func Dir() string { return filepath.Join(settings.Dir(), "library") }

func path() string { return filepath.Join(settings.Dir(), "library.json") }

// file is the file l was read from, or path() for one made in memory.
func (l *Library) file() string {
	if l.from != "" {
		return l.from
	}
	return path()
}

func readSaved() (*Library, error) {
	l := &Library{from: path()}
	savedMu.RLock()
	b, err := edit.Read(l.from)
	savedMu.RUnlock()
	if err != nil {
		return nil, err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, l); err != nil {
			return nil, fmt.Errorf("%s: %w", l.from, err)
		}
	}
	return l, nil
}

// hubOn is whether the saved library has the MCP hub on (MCPHub), read
// once each time the file changes. The gateway asks it on every request
// to the hub, and reading the whole library for it each time was 30 MB
// of what a live magpie allocated in 35 minutes.
func hubOn() bool {
	savedMu.RLock()
	defer savedMu.RUnlock()
	on, err := filememo.ReadNow("library mcp hub", path(), func(b []byte) (bool, error) {
		var l struct {
			MCPHub bool `json:"mcpHub"`
		}
		if b = edit.TrimBOM(b); len(b) == 0 {
			return false, nil
		}
		err := json.Unmarshal(b, &l)
		return l.MCPHub, err
	})
	return err == nil && on
}

func load() (*Library, error) {
	l, err := readSaved()
	if err != nil {
		return nil, err
	}
	if l.Applied == nil {
		l.Applied = map[string]*Applied{}
	}
	l.healMarketLines()
	l.leaveUsersOut() // a token typed as an address's user name (skill_from.go, #8178)
	l.stampRemote()   // a remote agent recorded before RemoteSeen, seen now (remote_agents.go)
	for _, p := range l.Projects {
		l.pruneSkillsOff(p) // a project's off of a skill no longer on for that agent (project_scope.go, #8592)
	}
	return l, nil
}

func (l *Library) save() error {
	sort.Slice(l.MCP, func(i, j int) bool { return l.MCP[i].Name < l.MCP[j].Name })
	// a paused server given an agent, however, is on again
	for _, s := range l.MCP {
		if len(s.Agents) > 0 {
			s.Hidden, s.Paused = false, nil
		}
	}
	sort.Slice(l.Skills, func(i, j int) bool { return l.Skills[i].Name < l.Skills[j].Name })
	sort.Slice(l.Projects, func(i, j int) bool { return l.Projects[i].Dir < l.Projects[j].Dir })
	// an entry with nothing in it is no record of what magpie wrote, and
	// is not kept: a sync that only looked at an agent used to leave one
	// behind, one per agent, and the write its save brought into a file
	// otherwise unchanged was caught red by a test of the CLI's (#4247)
	for id, a := range l.Applied {
		if a.empty() {
			delete(l.Applied, id)
			continue
		}
		sort.Strings(a.MCP)
		sort.Strings(a.Skills)
	}
	// a skill or server on no agent is on none, [] not null: a list sorted
	// with slices.Sorted, or cloned, from an empty one is nil (#1217)
	for _, s := range l.Skills {
		s.Agents = orNone(s.Agents)
	}
	for _, s := range l.MCP {
		s.Agents = orNone(s.Agents)
	}
	l.leaveUsersOut()
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	to := l.file()
	savedMu.Lock()
	defer savedMu.Unlock()
	if err := edit.WriteAtomic(to, append(b, '\n')); err != nil {
		return err
	}
	return nil
}

func (l *Library) applied(agent string) *Applied {
	a := l.Applied[agent]
	if a == nil {
		a = &Applied{}
		l.Applied[agent] = a
	}
	return a
}

func (l *Library) server(name string) *Server {
	for _, s := range l.MCP {
		if s.Name == name {
			return s
		}
	}
	return nil
}

func (l *Library) skill(name string) *Skill {
	for _, s := range l.Skills {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// A name is what a server or a skill is called in every agent's file, and
// a skill's folder: it has to be a bare key in TOML and a plain file name.
var nameRe = capre.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`, 64)

func checkName(kind, name string) error {
	if !nameRe.MatchString(name) {
		return fmt.Errorf("%s name %q: use letters, digits, - and _ only", kind, name)
	}
	return nil
}

// An agent's id is a name, or one in a WSL distro's
// (codex@wsl:Ubuntu-24.04): distroRe is the distro's name. Either can be
// one of the agent's profiles, agent#profile (claude#magpie-desktop, a
// Claude Code config folder; hermes#work, omp#work): the Library's pages
// show those as agents of their own, so every route that takes an agent
// takes them (@AXmake110 on X: a plugin couldn't be turned off for
// claude#magpie-desktop). distroRe is the profile's name too: a plain
// file name, as the id names files of the agent's (fileName).
var distroRe = capre.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`, 64)

func checkAgent(id string) error {
	name, distro, wsl := strings.Cut(id, "@wsl:")
	name, profile, prof := strings.Cut(name, "#")
	if !nameRe.MatchString(name) || prof && !distroRe.MatchString(profile) || wsl && !distroRe.MatchString(distro) {
		return fmt.Errorf("agent %q: not an agent's id", id)
	}
	return nil
}

// fileName is an agent's id as the name of a file or folder of its:
// Windows has no colon in one, so a WSL agent's is codex@wsl.Ubuntu.
func fileName(id string) string { return strings.Replace(id, "@wsl:", "@wsl.", 1) }

// set turns id on or off in a list of agent ids, which stays sorted.
func set(list []string, id string, on bool) []string {
	i := slices.Index(list, id)
	switch {
	case on && i < 0:
		list = append(list, id)
		sort.Strings(list)
	case !on && i >= 0:
		list = slices.Delete(list, i, i+1)
	}
	return list
}

// change runs f on the library under the lock, saves it, and writes what
// changed into the agents. The processes of a server taken out are ended
// after, with the lock let go (mcp_reap.go).
func change(f func(l *Library) error) (*Result, error) {
	return changeAs(f, false)
}

// changeMCP is change for one to the MCP servers alone (their agents,
// settings, tools), which writes only the agents' MCP files: the servers'
// entries, the router's, the tool rules beside them, and the projects'.
// A whole sync went through every agent's skills too, copies hashed and
// all, and on Windows ticking Magpie Artifacts on ~30 agents said Saving…
// for about a minute (zysicyj on X). Should f, or what change does after
// it, have changed anything else, every agent is written as change does.
func changeMCP(f func(l *Library) error) (*Result, error) {
	return changeAs(f, true)
}

func changeAs(f func(l *Library) error, mcp bool) (*Result, error) {
	res, err := changeLocked(f, mcp)
	if res != nil && len(res.dropped) > 0 {
		ending(res.dropped)
	}
	return res, err
}

func changeLocked(f func(l *Library) error, mcp bool) (*Result, error) {
	mu.Lock()
	defer mu.Unlock()
	l, err := load()
	if err != nil {
		return nil, err
	}
	// what a subagent's file says first, for f to change that
	var was []byte
	if mcp {
		was = l.beyondMCP()
	}
	if err := f(l); err != nil {
		return nil, err
	}
	l.foldBeside() // a skill that went in beside itself (skill_beside.go)
	if err := l.save(); err != nil {
		return nil, err
	}
	pruneServerIcons(l) // a server's own icon it no longer has (server_icon.go)
	var res *Result
	if mcp && was != nil && bytes.Equal(was, l.beyondMCP()) {
		res = l.syncMCPOnly()
	} else {
		res = l.sync()
	}
	return res, l.save()
}

// beyondMCP is the library but for its MCP servers and what goes with
// them, as saved: a change to the servers alone leaves it as it was. Nil
// when it can't be told.
func (l *Library) beyondMCP() []byte {
	c := *l
	c.MCP, c.Projects, c.Applied, c.Icons = nil, nil, nil, nil
	c.MCPHub, c.BridgesOn, c.BridgesOffered = false, nil, nil
	c.RemoteAgents, c.RemoteSeen = nil, nil // magpie writes nothing for them (remote_agents.go)
	b, err := json.Marshal(&c)
	if err != nil {
		return nil
	}
	return b
}
