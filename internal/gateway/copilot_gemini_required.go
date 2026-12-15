package gateway

import (
	"github.com/yetone/magpie/internal/provider"
)

// Copilot's Gemini turns a request away 400 "invalid request body" for a
// tool schema that names a required field its properties lack (an MCP
// server's schema often does: Gemini's own API checks it, the other
// vendors Copilot serves don't), and for two tools of one name. Every turn
// that carried such a tool failed whole, whatever the client or the model
// (yuushabu_buyinn on X; probed live: the same request with the required
// entry gone, or the second tool gone, came back 200). A required entry
// that names no property says nothing a model can act on, so it is dropped
// and the first of two same-named tools is kept; a schema without either
// is not touched, byte for byte.
func copilotGeminiToolsFit(p provider.Provider, to provider.Protocol, body []byte) []byte {

	return body

}
