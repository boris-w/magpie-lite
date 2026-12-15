// Package cli is magpie's command line: every command, and the app, tray
// and TUI it opens (the root's main.go only calls Main).
package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/yetone/magpie/internal/androiddns"
	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/applog"
	"github.com/yetone/magpie/internal/coderun"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/netproxy"
	"github.com/yetone/magpie/internal/notices"
	"github.com/yetone/magpie/internal/proc"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/termsafe"
	"github.com/yetone/magpie/internal/update"
)

// version is the root main package's, set at build time
// (-ldflags "-X main.version=…") and handed over by Main.
var version = "dev"

// mainUsage lists the commands included in this binary.
func mainUsage() string {

	var b strings.Builder
	b.WriteString("Magpie Lite — AI gateway\n\n")
	if hasGUI {
		b.WriteString("  magpie                         open the app and menu bar panel\n")
	} else {
		b.WriteString("  magpie                         open the gateway in a browser\n")
	}
	for _, cmd := range gatewayCommands {
		b.WriteString(usageLines(cmd))
	}
	return b.String()

}

const usage = `  magpie tray                     start in the menu bar only
  magpie panel                    open the menu bar icon's quick panel, or close it
  magpie web [--addr host:port] [--lan] [--no-open] [--tls-cert <file> --tls-key <file>]
                                  the app's window in a browser, with the gateway (no desktop needed: WSL, a server over SSH)
                                  a new key each run, signed in until the next; MAGPIE_WEB_KEY (16+ letters, digits, - . _ ~) keeps one, signed in for 400 days
                                  behind a reverse proxy, MAGPIE_WEB_URL=https://<the page there> prints the link through it
                                  --tls-cert/--tls-key: the page and the gateway over https:// to other computers
  magpie library [sync|mcp|skill]   manage MCP servers and skills (magpie library help)
  magpie providers                list your providers: host, key, models, who uses them
  magpie presets                  the vendors magpie knows: add one with just a key
  magpie provider add <preset> <key|-> e.g. magpie provider add deepseek sk-…
  magpie provider add <name> k=v…      a custom vendor (magpie provider for the fields)
  magpie provider key|models|test|rm <id>
  magpie provider fallback <id> <provider/model>…   use these when it's out of quota or down
  magpie models                   every model served, as provider/model
  magpie model name <provider/model> <name>|--reset       the name a model goes by, everywhere
  magpie model efforts <provider/model> <l>,<l>|--reset   the reasoning levels a model offers (magpie model help)
  magpie model api <provider/model> chat|responses|anthropic|gemini|auto   the API a model is asked on
  magpie groups                   routing groups: several models agents pick as one, group/<id>
  magpie group add <name> models=<m1>,<m2> [routing=smart|order|rotate|usage|pace|weight|free|fast|cheap|drain|pace-drain|expiring|free-cheap|fit] [stays=auto|session|turn|off]
  magpie group <id> | set <id> k=v… | rm <id>   show, change or remove one (magpie group help for more)
  magpie serve [--web[=host:port]] [--tls-cert <file> --tls-key <file>]
                                  run the gateway alone (the app runs it too); --web serves magpie web's page too, from the same process (127.0.0.1:3430 unless told);
                                  with a certificate and key (PEM; MAGPIE_TLS_CERT, MAGPIE_TLS_KEY) other computers reach both over https://
  magpie healthcheck [--addr host:port]
                                  exit 0 when the gateway answers (a container's HEALTHCHECK). It looks where
                                  --addr says, else at MAGPIE_ADDR, else where the running magpie wrote down
                                  that it listens, else at the port in Settings' Gateway address
  magpie status [--json] [--addr host:port]
                                  which magpie serves the gateway: its role (app, tray, web, serve), pid,
                                  version and listen address, also in <config folder>/gateway.json
  magpie mtls [on|off|issue <device>|list|revoke <device>]
                                  require a client certificate magpie issued from other computers (mTLS)
  magpie lan [on|off]             share the gateway with other computers on this network, or keep it on this computer (127.0.0.1)
  magpie https [on|off|trust|untrust|import <files>|remove|ca]
                                  magpie at https://: trust makes this computer trust https://localhost; other
                                  computers get your certificate or one magpie's own CA signs
  magpie log [--path] [-n N] [-f]  where magpie's logs are, to send with a report: the app's (app.log), the service's; -n prints the app log's last N lines, -f follows it
  magpie gateway-key list|add <name> [--read-only]|rotate <id> [--key -]|remove <id>   manage the keys clients use to call a shared gateway
  magpie gateway-key limit <id> [list|off|reset [n]|remove <n>|[add] day|week|month|<N>d|<N>h|account --tokens N --cost USD --cache-reads --model openai/*]   a key's own limits, and what it used; --model counts only those models; account --account <provider>/<account> --window <name> follows that window, --stop-at 80 stops the key at 80% of it
  magpie gateway-key models <id> [all|none|<provider>/<model>|<provider>/* ...]   the models a key may use, every one unless it names some; none: MCP servers only
  magpie gateway-key accounts <id> [all|<provider>/<account>|<provider>/!<account>|@<group>|!@<group> ...]   the accounts a key may use, or keeps out
  magpie gateway-key groups [add <name> <account>...|set <group> <account>...|rename <group> <name>|remove <group>]   named account groups a key's accounts can name
  magpie gateway-key quotas <id> [on|off]   whether a key held to a budget, models or accounts is told the quotas of what it may use
  magpie gateway-key kinds <id> [all|chat]   whether a key's /v1/models lists its image, video, embedding and rerank models too
  magpie gateway-key concurrency <id> [<n>|off] [no-queue|queue]   at most n of a key's requests at once; the rest wait their turn, or with no-queue are turned away at once
  magpie gateway-key sessions <id> [<n>|off]   at most n of a key's conversations at once; a new one past them is turned away until one has been idle 30 minutes
  magpie gateway-key mcp <id> [all|none|<server>|<server>/<tool> ...]   the MCP servers and tools a key may use
  magpie gateway-key access <id> [read-only|full]   read-only: the key reads quotas and usage (GET /, /v1/magpie/quotas, /v1/magpie/usage) and uses no model, MCP server or write
  magpie gateway-key admin <id> [off|local|any]   let the key manage providers, accounts and gateway keys through /v1/magpie/admin/ (local: from this computer only)
  magpie gateway-key move <id> <place>   put a key at a place in the list (from 1), the order list and the app show them in
  magpie gateway-key issue --ttl 1h [--name n] [--models a,b] [--accounts a,b] [--tokens N] [--cost USD] [--read-only] [--from <id>] [--json]
                                         a short-lived key (1m to 30 days) that stops working by itself; --from holds it to a key that issues keys; prints the key
  magpie gateway-key issuer <id> [on|off]   let a key issue short-lived keys under itself (POST /v1/magpie/keys with it), each held to its models, accounts, limits and life
  magpie gateway-key oidc add --key <id> --repo owner/name [--ref refs/heads/main] [--environment name] [--claim name=value]… [--ttl 1h] [--issuer URL] [--audience aud]
                                         let a CI job's OIDC token (GitHub Actions by default) be traded for a key issued under <id> (POST /v1/magpie/keys/oidc); oidc list | remove <rule id>
  magpie usage [today|7d|30d|all] tokens and cost per agent, model and subscription account (30d)
  magpie usage --csv [--account <name>] [--provider <id>] [today|7d|30d|all]   every request as CSV (or one account's, one provider's): the model asked for, sent and served, tokens, cost, time, status, account
  magpie usage [--csv [--account <name>] [--provider <id>]] --last <dur>|--days <n>   the same for a window ending now (24h, 90m, 1.5 days), not from a midnight
  magpie quota [<provider>] [--json]  what is left of every subscription, plan and key balance
  magpie quota wait <provider|account> [--timeout <d>] [--quiet]
                                  block until that subscription (any of its accounts) or account has allowance again
  magpie quota history [<provider|account>] [--days N] [--json]
                                  each window's readings over time, kept 45 days
  magpie licenses                 the third-party notices of what magpie is built with
`

var (
	bold  = lipgloss.NewStyle().Bold(true)
	muted = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#8B8F98", Dark: "#7C8290"})
	faint = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#C4C7CE", Dark: "#4A4F5A"})
	green = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#0F9D58", Dark: "#7EE2A8"})
)

// Main runs magpie with os.Args, at the version the build was stamped with.
func Main(v string) {
	version = v
	// before anything looks a name up: on Android, Go's resolver finds no
	// resolv.conf and asks this machine's port 53, where nothing answers
	// (#2872)
	androiddns.Install()
	// The MCP router runs code mode in a child with its own time and
	// memory limits. Handle it before opening any application files.
	if coderun.Helping() {
		os.Exit(coderun.Main())
	}

	// before anything reads or writes a file: no home, or a relative one,
	// would put the agents' configs and magpie's keys under the working
	// folder. What needs no file still answers (magpie version in a
	// container or a script without HOME): run makes magpie's folders first.
	ignored, err := appdir.CheckEnv()
	if err != nil {
		if len(os.Args) > 1 {
			switch os.Args[1] {
			case "-v", "--version", "version":
				fmt.Println("magpie", version)
				return
			case "-h", "--help", "help":
				fmt.Print(mainUsage())
				return
			case "licenses":
				fmt.Print(notices.Text)
				return
			}
		}
		fmt.Fprintln(os.Stderr, "magpie:", err)
		os.Exit(1)
	}
	// moved to a disk that isn't connected: never an empty magpie in its place
	unreachableStop(os.Args[1:])
	slices.Sort(ignored)
	for _, v := range ignored {
		fmt.Fprintf(os.Stderr, "magpie: ignoring %s: not an absolute path (the programs magpie starts still get it)\n", v)
	}

	endProbesOnSignal()
	gateway.Version = version
	netproxy.Install()
	update.GUI = hasGUI
	err = run(os.Args[1:])
	proc.EndProbes() // a CLI still being asked something isn't left to init

	if err != nil {
		// a command with exit codes of its own (quota wait) says which
		code := 1
		var e exitError
		if errors.As(err, &e) {
			code = e.code
		}
		if msg := err.Error(); msg != "" {
			fmt.Fprintln(os.Stderr, "magpie:", termsafe.Text(msg))
		}
		exit(code)
	}
	exit(0)
}

// exit ends magpie with code, every plugin host it started ended and
// waited for first: a host whose stdin closes leaves only once its calls
// are answered, and one still asking a browser-backed plugin for its
// models outlived the command that started it, its Chrome profiles held
// (#7146).
func exit(code int) {
	applog.Ended(fmt.Sprintf("exit code %d", code)) // the app's run, when this is one
	endProcess(code)
}

// startUp runs before a command reads the gateway configuration.
var startUp = func() {
	makeDirs()
	settings.Migrate()
	// a vendor's keys saved a provider each ("NVIDIA #001"…) are one
	// provider with those keys, before anything lists them
	if _, err := provider.FoldCopies(); err != nil {
		fmt.Fprintf(os.Stderr, "magpie: providers.json: %v\n", err)
	}
	// what was picked by a provider's id before it was renamed or folded
	// names it by the one it has now (#8934)
	if err := provider.HealRenamed(); err != nil {
		fmt.Fprintf(os.Stderr, "magpie: renamed providers: %v\n", err)
	}
	// Settings' search fetch, which turned DeepSeek's native web tools on
	// before they had a switch of their own, turns that switch on once
	// (#9689)
	if _, err := provider.CarryNativeFetch(); err != nil {
		fmt.Fprintf(os.Stderr, "magpie: DeepSeek web fetch: %v\n", err)
	}
	// the providers and settings read once for every agent's fields, which
	// the moves below look at (a write among them reads them again)

}

// servesPages is whether magpie run with args serves plugins' pages,
// and so runs the services they talk to (plugin.ServePages): the app,
// tray, web, serve and the TUI do; a command that does its work and
// ends doesn't.
func servesPages(args []string) bool {
	if len(args) == 0 {
		return true
	}
	if strings.HasPrefix(strings.ToLower(args[0]), "magpie:") {
		return hasGUI
	}
	switch args[0] {
	case "web", "serve", "tray", "app", "gui", "panel", "-Embedding":
		return true
	}
	return false
}

// Use the same commands for discovery and dispatch. Reject a local
// agent's name before a launcher, import or client migration can run.
var gatewayCommands = []string{
	"web", "serve", "status", "healthcheck", "providers", "presets", "provider",
	"models", "model", "groups", "group", "gateway-key", "library", "usage", "quota", "lan",
	"https", "mtls", "log", "version", "licenses", "help",
}

func gatewayCommand(cmd string) bool {
	switch cmd {
	case "lib", "-v", "--version", "-h", "--help", "quotas", "logs":
		return true
	case "tray", "app", "panel", "gui", "-Embedding":
		return hasGUI
	}
	return slices.Contains(gatewayCommands, cmd)
}

func run(args []string) error {
	if len(args) != 0 {
		if !gatewayCommand(args[0]) {
			return fmt.Errorf("command %q is not available in Magpie Lite. Run magpie --help for gateway commands", args[0])
		}

	}
	// a command that saved a provider or a group ends with the agents'
	// files written, which its save no longer waits for; and a test's run
	// leaves catalog.Changed as it found it
	if helpAsked(args) {
		fmt.Println(strings.TrimRight(helpFor(args), "\n"))
		return nil
	}
	// nor is a flag no command takes ever read as a name, a key or a
	// model: `magpie gateway-key add --readonly` made a full-access key
	// named "--readonly" (#8932)
	if f := strayFlag(args); f != "" {
		return fmt.Errorf("unknown flag %s: nothing was changed\n\n%s", f, strings.TrimRight(helpFor(args), "\n"))
	}
	// nor is anything for the version or the notices: startUp read the
	// providers, which started a plugin host beside the running gateway's
	// (#7146)
	if len(args) > 0 {
		switch args[0] {
		case "-v", "--version", "version":
			fmt.Println("magpie", version)
			return nil
		case "help":
			fmt.Print(mainUsage())
			return nil
		case "licenses":
			fmt.Print(notices.Text)
			return nil
		}
	}
	if len(args) > 0 && args[0] == "healthcheck" {
		return healthcheck(args[1:]) // every few seconds in a container: nothing else
	}
	if len(args) > 0 && args[0] == "mtls" {
		// magpie's CA and the client certificates it issued: nothing
		// else is read or moved
		return mtlsCmd(args[1:])
	}
	if len(args) > 0 && args[0] == "lan" {
		// Share on local network: the setting, which the serving gateway
		// follows, nothing else
		return lanCmd(args[1:])
	}
	if len(args) > 0 && args[0] == "https" {
		// HTTPS: the setting, the certificate, magpie's CA and this
		// computer's trust of its local CA (behind the system's prompt),
		// nothing else
		return httpsCmd(args[1:])
	}
	if len(args) > 0 && (args[0] == "log" || args[0] == "logs") {
		// where magpie's logs are, and the app log's last lines: reads
		// files, and moves nothing
		return logCmd(args[1:])
	}

	// magpie serve beside another magpie serving the gateway (the app, a
	// service, the copy an update left) waits for the port before it moves
	// or starts anything, rather than doing it all to fail to bind (#4938)
	if len(args) > 0 && args[0] == "serve" && plainServe(args[1:]) {
		awaitGatewayFree(gatewayFreeEvery)
	}
	startUp()
	gateway.WhileServing = append(gateway.WhileServing, library.KeepSkillsCurrent)

	if len(args) == 0 {
		if hasGUI {
			return runOpened()
		}

		gateway.Serves = "web"
		return webCmd(nil)

	}
	// a magpie:// link the system handed over (Windows, Linux): the app
	// opens it for the user to confirm

	// how this process was started, for the Routing page of another magpie on
	// this computer to name the one that serves the gateway (#2606)
	switch args[0] {
	case "web", "serve", "tray":
		gateway.Serves = args[0]
	case "app", "gui", "panel", "-Embedding":
		gateway.Serves = "app"
	}
	switch args[0] {
	case "web":
		return webCmd(args[1:])
	case "app", "gui":
		// `magpie gui settings`: the window on that tab, as a restart to
		// update from it comes back (update.RelaunchArgs)
		if len(args) > 1 {
			return runWindow(args[1])
		}
		return runGUI(true, "")
	case "tray":
		return runGUI(false, "")
	case "-Embedding":
		// Windows starting magpie for a click on one of its notifications
		// (a usage alert, #368) left in the Action Center after it quit:
		// the window, on the Usage page
		return runWindow("usage")
	case "panel":
		return runPanel()
	case "-h", "--help", "help":
		fmt.Print(mainUsage())
		return nil
	case "library", "lib":
		return libraryCmd(args)
	case "providers":
		return providers()
	case "presets":
		return presets()
	case "provider":
		return providerCmd(args)
	case "models":
		return models(args[1:])
	case "model":
		return modelCmd(args[1:])
	case "groups":
		return groups()
	case "group":
		return groupCmd(args)
	case "serve":
		return serveCmd(args[1:])
	case "gateway-key":
		return gatewayKeys(args)
	case "usage":
		return usageCmd(args)
	case "quota", "quotas":
		return quotaCmd(args)
	case "status":
		return statusCmd(args[1:])
	}

	return fmt.Errorf("unknown gateway command %q", args[0])

}

func pad(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// exitError is an error that ends magpie with its own exit code rather
// than 1; with no err, nothing is printed.
type exitError struct {
	code int
	err  error
}

func (e exitError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}

func (e exitError) Unwrap() error { return e.err }
