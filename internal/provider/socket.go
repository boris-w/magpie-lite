package provider

import (
	"context"
	"net"
	"net/url"
	"strings"
)

// The ways a provider's Socket is set: SocketAuto tries the Responses
// WebSocket and leaves a host that refuses its handshake to HTTP for a
// while; SocketOn tries it every turn; SocketOff is HTTP alone, where
// the default would be the socket. "" is the default (SocketMode).
const (
	SocketAuto = "auto"
	SocketOn   = "on"
	SocketOff  = "off"
)

// ParseSocket is the Socket v sets: auto, on, off (off, no or false), or
// "" for the default (default or empty); ok is false for anything else.
func ParseSocket(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case SocketAuto:
		return SocketAuto, true
	case SocketOn, "yes", "true":
		return SocketOn, true
	case SocketOff, "no", "false":
		return SocketOff, true
	case "", "default":
		return "", true
	}
	return "", false
}

// SocketMode is how p's Responses turns go: SocketAuto, SocketOn, or ""
// for HTTP alone. A Socket the user set is kept; unset, a provider at an
// https Responses URL is auto (SocketByDefault): OpenAI's own API, as
// Codex's built-in OpenAI provider speaks its WebSocket mode to it
// (supports_websockets in codex-rs's create_openai_provider), and a relay
// too. There a conversation's next turn goes as its new input after
// previous_response_id, even with store false, where HTTP sends the whole
// conversation every turn (KawaiiZapic on X). A relay is held to more
// (SocketRelay): one that refuses the socket is spoken HTTP for hours,
// and a delta it doesn't answer as one is sent whole.
func (p Provider) SocketMode() string {
	if p.AsksWhole() {
		// its replies are asked whole (StreamOff), which the socket never
		// gives
		return ""
	}
	switch p.Socket {
	case SocketOff:
		return ""
	case SocketAuto, SocketOn:
		return p.Socket
	}
	if p.SocketByDefault() {
		return SocketAuto
	}
	return ""
}

// SocketByDefault says p's turns go over the Responses WebSocket with
// Socket unset (SocketMode): ChatGPT or a key's https Responses URL,
// except another magpie, whose turns go as deltas over HTTP already
// (remote_delta.go in the gateway), and a plugin's.
func (p Provider) SocketByDefault() bool {
	if !p.TakesSocket() || p.IsRemoteMagpie() {
		return false
	}
	if p.ID == "codex" {
		return true
	}
	u, err := url.Parse(strings.TrimSpace(p.Responses))
	return err == nil && u.Scheme == "https" && u.Host != ""
}

// openAIHost says host is OpenAI's own API.
func openAIHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.EqualFold(host, "api.openai.com")
}

// TakesSocket says p can have its turns go over the Responses WebSocket
// (Socket): the built-in ChatGPT subscription, or a provider of a key with
// a Responses URL (#9074). Another signed-in account or a plugin's provider
// has its own way there, and Mistral's Responses API has no socket
// (MistralResponses).
func (p Provider) TakesSocket() bool {
	return p.Responses != "" && !p.IsVertex() && !p.MistralResponses()
}

type socketKey struct{}

// socketAt is where a provider's Responses turns are, and whether a host
// that refuses the socket is left to HTTP for a while; zero for a provider
// whose turns go over HTTP alone.
type socketAt struct {
	host, path string
	shun       bool
	// relay: a host other than OpenAI's own API, not set on
	// (SocketRelay)
	relay bool
	// copilot: a Copilot account's turns, at whatever API host its
	// session names (CopilotSocketTurn)
	copilot bool
}

// withSocket is ctx carrying where p's turns may go over the Responses
// WebSocket; one that has none hides any it carried before, so a
// provider never takes another's.
func withSocket(ctx context.Context, p Provider) context.Context {
	at, ok := p.socketAt()
	if !ok {
		if _, had := ctx.Value(socketKey{}).(socketAt); had {
			return context.WithValue(ctx, socketKey{}, socketAt{})
		}
		return ctx
	}
	return context.WithValue(ctx, socketKey{}, at)
}

func (p Provider) socketAt() (socketAt, bool) {
	// ChatGPT's turns go to the Codex backend, where SocketTurn reads its
	// saved socket= (#9074)
	if p.ID == "codex" {
		return socketAt{}, false
	}
	if p.copilotSocket() {
		return socketAt{copilot: true, shun: true}, true
	}
	mode := p.SocketMode()
	if mode == "" || !p.TakesSocket() {
		return socketAt{}, false
	}
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(p.Base(Responses)), "/"))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return socketAt{}, false
	}
	return socketAt{host: u.Host, path: u.Path + "/responses", shun: mode != SocketOn,
		relay: mode != SocketOn && !openAIHost(u.Host)}, true
}

// A Copilot account's Responses turn goes over Copilot's Responses
// WebSocket, at the same /responses address, for a model whose
// supported_endpoints list "ws:/responses", as Copilot Chat sends it
// (microsoft/vscode extensions/copilot chatEndpoint.ts: useWebSocket,
// ModelSupportedEndpoint.WebSocketResponses). There a conversation's next
// turn goes on the same socket as its new input after
// previous_response_id with store false, where over HTTP Copilot answers
// previous_response_id 400 "previous_response_id is not supported" and
// every turn goes whole (yuushabu_buyinn on X: 129 GB up for 31 GB down).
// Socket "off" keeps an account's turns on HTTP.
func (p Provider) copilotSocket() bool {
	return false
}
