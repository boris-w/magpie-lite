package library

// fx (fx.sh, Vercel Labs) reads its user-wide MCP servers from mcp.json in
// its folder, ~/.fx (src/builtins/mcp.zig configPathFromHome; vercel-labs/fx
// 5735c905). The servers are under "mcp", or "mcpServers" as other
// clients' files have them; with both there fx reads "mcp" alone
// (src/core/mcp/project_config.zig serversOf). Its own `fx mcp add` writes
// a command as command/args/env with no type, and a url with type "http"
// or "sse" beside it, headers under "headers"
// (src/core/mcp_host/config_file.zig). Each entry is read on its own: one
// fx can't read is left out with a note and the others load, from 0.0.15
// (CHANGELOG 0.0.15; 0.0.14's readProfile failed the whole file), so an
// older fx is given none.

import (
	"errors"
	"net/url"
	"strings"
)

// fxURLOK is whether fx connects to the url (http_config.zig
// validateEndpoint): https, or http to 127.0.0.1, localhost or [::1],
// with no user or password and no fragment.
func fxURLOK(u string) bool {
	p, err := url.Parse(strings.TrimSpace(u))
	if err != nil || p.User != nil || p.Fragment != "" || strings.Contains(u, "#") {
		return false
	}
	return desktopURLOK(u)
}

// fxReserved are the headers fx sets itself and refuses in an entry
// (http_config.zig validateStaticHeaders), mcp-param-* too.
var fxReserved = map[string]bool{
	"accept": true, "accept-encoding": true, "connection": true, "content-length": true,
	"content-type": true, "host": true, "last-event-id": true, "mcp-method": true,
	"mcp-name": true, "mcp-protocol-version": true, "mcp-session-id": true,
	"transfer-encoding": true,
}

var (
	errFxURL  = errors.New("fx connects to a remote server only over https, or over http on this computer")
	errFxAuth = errors.New("fx refuses an Authorization header in its own mcp.json: sign in to the server from fx (fx mcp login), or give the token through bearer_token_env there")
	errFxHead = errors.New("fx sets this header itself and refuses the server with it")
)

// fxTakes says why fx can't be given s in its mcp.json, nil when it can:
// fx refuses an Authorization header in the user-wide file (a project's
// .mcp.json alone may have one, project_config.zig parseRemoteHeaders),
// a header it sets itself, and a url it doesn't connect to. The hub's
// entry with its key in a header (a distro's fx reaching this computer)
// is refused so, and each server goes in on its own (hubWhy).
func fxTakes(s *Server) error {
	if !s.Remote() {
		return nil
	}
	// the page's probe of whether fx takes a remote server at all has no
	// url, and is answered as a plain https one (TestRemoteProbeAsAnHTTPSServer)
	if s.URL != "" && !fxURLOK(s.URL) {
		return errFxURL
	}
	for k := range s.Headers {
		l := strings.ToLower(strings.TrimSpace(k))
		switch {
		case l == "authorization":
			return errFxAuth
		case fxReserved[l] || strings.HasPrefix(l, "mcp-param-"):
			return errFxHead
		}
	}
	return nil
}
