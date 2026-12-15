package gateway

import (
	"context"
	"net/http"

	"github.com/yetone/magpie/internal/provider"
)

// serveAgent is serve for a request an agent sent: the agent middleware
// of the gateway's middleware point (gwmw.Agents: the JS gateway middleware
// plugins, internal/middleware, while plugins/middleware is on) see its
// body first, and its reply on the way back, in the agent's own API.
// magpie's own requests through serve (titles, the router's classifier,
// search and vision stand-ins) go without them, as their replies are
// magpie's to read.
func (s *Server) serveAgent(w http.ResponseWriter, r *http.Request, from provider.Protocol, body []byte) {
	// what came in, for the agent's request kept as it came: changed
	// below (a hook, a middleware, a held conversation), it goes as
	// changed (plugin_as_sent.go)
	// the agent's own turn, which the user's model for requests masking
	// would change is for (maskRouteFor)
	r = agentTurn(r)
	// a Responses request naming the response it follows is given the
	// conversation whole before anything reads it (prev_response.go)
	w, r, body, kept := previousResponse(w, r, from, body)
	defer kept()
	if id := keptTurnLost(r); id != "" {
		// another magpie's delta after a turn this one doesn't hold:
		// it sends the conversation whole (remote_delta.go)
		writePrevNotFound(w, id)
		return
	}
	body, stopped := s.toolLoopGuard(w, r, from, body)
	if stopped {
		return
	}
	s.serve(w, r, from, body)
}

// ownAsk marks a request made by the gateway itself.
func ownAsk(ctx context.Context) context.Context {
	return context.WithValue(ctx, agentTurnKey{}, false)
}

func gatewayQuery(req *Request) string {
	for i := len(req.Messages) - 1; i >= 0; i-- {
		m := req.Messages[i]
		if m.Role != "user" {
			continue
		}
		if query := userSaid(m); query != "" {
			return query
		}
	}
	return ""
}
