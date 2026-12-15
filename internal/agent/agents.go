package agent

import (
	"os"
	"path/filepath"

	"github.com/yetone/magpie/internal/appdir"
)

// others are clients that reach the gateway without being agents magpie
// sets up: known only by their requests, to be drawn with a logo.
var others = []*Agent{
	{ID: "vscode", Name: "VS Code", Icon: "vscode", UA: []string{"githubcopilotchat", "vscode_agent_host"}},
	{ID: "orca", Name: "Orca", Icon: "orca", UA: []string{"orca_desktop"}},
	{ID: "mothx", Name: "MothX", Icon: "mothx", UA: []string{"vibecoding"}},
	{ID: "cherry-studio", Name: "Cherry Studio", Icon: "cherrystudio", UA: []string{"cherry-studio", "cherrystudio"}},
	{ID: "zoo-code", Name: "ZooCode", Icon: "zoo-code", UA: []string{"zoocode"}},
	{ID: "pi-desktop", Name: "PI-Desktop", Icon: "pi-desktop", UA: []string{"pi-desktop"}},
	{ID: "stepcode", Name: "StepCode", Icon: "stepcode"},
	{ID: "jcode", Name: "Jcode", Icon: "jcode"},
	{ID: "prime-agent", Name: "Prime Agent", Icon: "prime-agent"},
	{ID: "snow", Name: "Snow", Icon: "snow"},
	{ID: "magpie", Name: "magpie", Icon: "magpie", UA: []string{"magpie"}},
	{ID: "curl", Name: "curl", Icon: "curl", UA: []string{"curl"}},
	// LobeHub reaches the gateway as a provider it was pointed at, with no
	// config magpie sets up. Its User-Agent names it, `lobehub/<version>`;
	// drawn with its logo on the Routing and Usage pages.
	{ID: "lobehub", Name: "LobeHub", Icon: "lobehub-color", UA: []string{"lobehub"}},
	// FlowDown (wiki.qaq.flow) and Bob (com.hezongyidev.Bob) set no
	// User-Agent of their own: FlowDown's sources have none, and Bob's
	// requests go out through the system's networking, which names the
	// app's executable first ("FlowDown/<build> CFNetwork/… Darwin/…").
	// Icons are the apps' own App Store icons (#shannnnnks on X).
	{ID: "flowdown", Name: "FlowDown", Icon: "flowdown-color", UA: []string{"flowdown"}},
	{ID: "bob", Name: "Bob", Icon: "bob-color", UA: []string{"bob/"}},
	// DimCode (dimcode.dev) says "DimCode/<version>", or "DimAgent/<version>"
	// to a provider set to send its identity (npm's dimagent 0.5.29,
	// resolveDimOAuthIdentityHeaders). It is arcships' own app, apart from
	// the Dim alpha magpie starts (dim.go); dimcode.dev's favicon is the
	// same mark as dim-color. Unknown, it read as the cube and "DimAgent"
	// on a Docker magpie's Routing page (Yayoi_no_yume on X)
	{ID: "dimcode", Name: "DimCode", Icon: "dim-color", UA: []string{"dimagent", "dimcode"}},
	// Kimi Code Desktop runs Kimi Code's engine on ~/.kimi-code, so it
	// reaches magpie through Kimi Code's config, under a client name of
	// its own ("kimi-code-desktop/…", jiabubu on Discord). Its icon is the
	// app's own, from KimiCode-1.2.1-win-x64.exe's build/icon.ico.
	{ID: "kimi-code-desktop", Name: "Kimi Code Desktop", Icon: "kimi-code-desktop", UA: []string{"kimi-code-desktop"}},
	// Kettu (kettu.sh) runs the user's own `codex app-server` with its name
	// as clientInfo, which Codex makes its originator and User-Agent
	// ("Kettu/0.169.0 (...)"), so its Codex turns were Kettu's and drawn
	// as the cube. The gateway counts those, with Codex's turn headers, as
	// Codex's now (codexForHost), as it does T3 Code's and Orca's; the name
	// is kept for the rest and for calls recorded before. Its icon is the
	// app's own build/icon.png, inside an SVG.
	{ID: "kettu", Name: "Kettu", Icon: "kettu-color", UA: []string{"kettu"}},
	// Raft (slock's raft-computer) runs Pi in each of its agents' folders;
	// Sessions lists those as Raft's (internal/sessions/raft.go), while
	// their requests say "pi (…)" and are Pi's
	{ID: "raft", Name: "Raft", Icon: "generic"},
	// The Amp usage plugin reports its calls under this client ID (#6158)
	{ID: "amp", Name: "Amp", Icon: "amp-color"},
	// CatPaw (Meituan's CatPaw IDE) runs its agent on its own models;
	// Sessions lists its conversations (internal/sessions/catpaw.go). Its
	// icon is the app's own, CatPawAI.icns of catpawai.dmg, cut to its tile
	// (KenyonCode on X)
	{ID: "catpaw", Name: "CatPaw", Icon: "catpaw"},
	// Proval (seoes/proval) is a code-review server the user points at a
	// model provider in its own web dashboard, kept in its database, so
	// there is no config magpie can write. Its model calls go out with the
	// User-Agent "Proval" and nothing after it (apps/api/src/agent/llm/
	// sender.ts, createLLMFetch), which is its id, matched whole as a name,
	// so it needs no UA prefix that a longer name could start with. Its
	// model list goes out as the OpenAI SDK's own ("OpenAI/JS 4.x"), which
	// only the key magpie-proval names. The icon is Proval's own mark,
	// packages/asset/mark.svg, its corners rounded as its dashboard draws it
	// (Norcleeh on Discord).
	{ID: "proval", Name: "Proval", Icon: "proval-color"},
	// Magpie Memory reading conversations into memories: its requests are
	// made as memdistill.Agent, by its token and never a User-Agent, and
	// drawn with the brain the Library's Memory tab has (the owner, 11-12)
	{ID: "memory", Name: "Memory", Icon: "memory"},
	// Hindsight (vectorize-io/hindsight) is an OpenAI-compatible memory
	// backend called by its own app and agent. It isn't an agent magpie
	// configures, but its requests are a first-class Usage and Routing client
	// drawn with Hindsight's own mark (#6177)
	{ID: "hindsight", Name: "Hindsight", Icon: "hindsight", Aliases: []string{"hindsight-agent"}, UA: []string{"hindsight"}},
}

// Clients is everyone whose requests the gateway knows by name: every
// agent, detected or not, and the others. It is what the Usage and
// Routing views draw a request's client with.
//
// It leaves WSL's distros unasked: their agents are never clients, and a
// wsl.exe that hangs held the Sessions and Usage pages' first open (Looks)
// and the gateway's naming of a request's agent for its timeouts, ~10s
// to 20s (shangyuan0818 on X).
func Clients() []*Agent {
	return ClientsIn(LibraryClients())
}

// ClientsIn adds clients recognized by their User-Agent alone.
func ClientsIn(all []*Agent) []*Agent {
	return append(all[:len(all):len(all)], others...)
}

func homes() (home, cfg string) {
	home, _ = os.UserHomeDir()
	cfg = appdir.Getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		cfg = filepath.Join(home, ".config")
	}
	return home, cfg
}

// ---- accessors -------------------------------------------------------------

// ---- option builders -------------------------------------------------------

// ---- agents ----------------------------------------------------------------
