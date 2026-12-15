package gateway

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/settings"
)

// Magpie Browser: the agents magpie serves use the user's own browser,
// its tabs signed in to whatever the user is, through the Magpie Browser
// extension (internal/browserext). Not a browser of magpie's own: a fresh
// profile is signed in to nothing, and an agent's own browser tool stops
// working when its account changes.
//
// The extension holds a WebSocket to BrowserExtensionPath, taken only from
// its own origin. An agent calls the tools at BrowserMCPPath (Streamable
// HTTP, or `magpie mcp browser` over stdio), and each call is handed to
// the extension, which carries it out with the DevTools protocol in the
// tab and answers with MCP content.
//
// Whose browser is whose: the tools act as the user wherever the browser
// is signed in, so a browser is used only by who it is the browser of.
// One on this computer (a loopback connection) is this computer's, and
// only this computer's agents use it. One elsewhere connects with a
// gateway key (magpie in a container, whose host's browser reaches it
// through a published port, or a browser on another computer), and is
// that key's: only callers with that key use it, and this computer's
// agents don't. A caller on another computer with no key, or with another
// key, is never handed a browser. Keyed callers' sessions are the key's
// own ("key:<id>/…", browserOwner), so a key names only its own browsers.
//
// The key the GUI writes into the extension's zip (OwnBrowserKey) is a
// browser key (access.Key.Browser): it opens BrowserExtensionPath and
// nothing else (readOnlyGuard), since the zip sits in Downloads and a copy
// of it must not spend the user's subscriptions. A browser connected with
// it is this computer's too only when it connected from this computer
// (local); a connection lives only while its key is on (watchKey).

// keyedSession is session as a caller with gateway key id names it: its
// own, so it reaches only that key's browsers whatever it says.
func keyedSession(id, session string) string { return "key:" + id + "/" + session }

// ownBrowserKeyFile holds the id of the gateway key this magpie's page
// made for the user's own browser, when magpie's folders are out of that
// browser's reach (magpie in a container, the page on another computer):
// the extension downloaded from the page connects with it.
func ownBrowserKeyFile() string { return filepath.Join(settings.Dir(), "browser-key") }

// OwnBrowserKey is the id SetOwnBrowserKey recorded; "" when there is
// none or it can't be read, and a browser with a key is then only that
// key's.
func OwnBrowserKey() string {
	b, err := os.ReadFile(ownBrowserKeyFile())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ScopeOwnBrowserKey makes the key the extension's zip was given
// (OwnBrowserKey) a browser key, if a magpie from before browser keys made
// it a full-access one: the extension, which holds the same secret, keeps
// connecting, and a copy of the zip left in Downloads no longer reaches a
// model, MCP server or stats. Only a key the GUI made for the zip is
// recorded there (gui's browserKey), so no key the user made is touched.
func ScopeOwnBrowserKey() {
	id := OwnBrowserKey()
	if id == "" {
		return
	}
	if err := access.ScopeBrowser(id); err != nil && !errors.Is(err, access.ErrNoKey) {
		log.Printf("Magpie Browser's gateway key %s: can't make it a browser key: %v", id, err)
	}
}
