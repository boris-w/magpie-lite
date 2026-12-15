package provider

// Accounts: agents the user has signed in to, offered as providers.
//
// Claude Code, Codex CLI (ChatGPT), and Copilot logins are subscriptions with
// models behind them. magpie reads the credentials the agent itself keeps on
// disk or in the macOS Keychain, so every other agent can use those models
// through the gateway. Nothing is stored twice: sign out of the agent and the
// provider is gone.

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/catalog"
)

// APIs lists the APIs model is served on, as the provider's last model
// list said: Copilot serves its GPT models on Responses alone and its
// Claude models on Chat and Anthropic's. nil is not known, and every API
// the provider speaks may be tried. One the user set for the model
// (SetModelAPI) is the only one.
func (p Provider) APIs(model string) []Protocol { return p.apisAmong(p.Speaks(), model) }

// apisAmong is APIs with the protocols p speaks found already.
func (p Provider) apisAmong(speaks []Protocol, model string) []Protocol {
	// the one the user said it is asked on, whatever the list says
	if proto, ok := p.apiSet(model); ok {
		if proto, ok := p.modelAPIAmong(len(speaks), proto); ok {
			return []Protocol{proto}
		}
	}
	return p.ListedAPIs(model)
}

// ListedAPIs are the APIs model is served on as its vendor says, whatever
// the user set: what APIs gives with nothing set (the editor's Auto).
func (p Provider) ListedAPIs(model string) []Protocol {

	// asked for every model of every agent: looked up, not the list
	// copied and scanned for each (2,500 models' /v1/models took 3s)
	for _, m := range p.liveByID(model) {
		if len(m.APIs) > 0 {
			out := make([]Protocol, len(m.APIs))
			for i, a := range m.APIs {
				out[i] = Protocol(a)
			}
			return out
		}
	}
	// Vertex AI serves Gemini on generateContent, its partner models
	// (publisher/model) on chat completions alone, and Claude on
	// Anthropic's Messages API alone
	if p.IsVertex() {
		if VertexPartner(model) {
			return []Protocol{Chat}
		}
		if VertexClaude(model) {
			return []Protocol{Anthropic}
		}
		return []Protocol{Gemini}
	}
	// Factory serves each model on the one API droid sends it on

	// Bedrock has no list to say it: Claude is served on Anthropic's
	// messages alone, OpenAI's GPT models on Responses and chat
	// completions, every other model (gpt-oss too) on chat completions
	// alone
	if p.IsBedrock() {
		if bedrockClaude(model) {
			return []Protocol{Anthropic}
		}
		if bedrockGPT(model) && p.Responses != "" {
			return []Protocol{Responses, Chat}
		}
		return []Protocol{Chat}
	}
	// OpenCode serves some models on OpenAI's Responses API only (Grok,
	// GPT) or Anthropic's (Claude, MiniMax), and turns the others away:
	// models.dev says which, in the list of the gateway its URL is at,
	// whatever catalog the provider was saved with (#1215)
	if p.IsOpenCode() {
		cats := p.openCodeCatalogs()
		if p.ZenFreeOnGo(model) {
			// one of Zen's free models, asked at Zen's free tier
			// (opencode_go_zen.go)
			cats = []string{"opencode"}
		}
		for _, c := range cats {
			if a := catalog.APIOf(c, model); a != "" {
				return []Protocol{Protocol(a)}
			}
		}
	}
	return nil
}

// Sign authenticates a request to the provider, refreshing what needs it.
// Plain providers get their key; accounts get the agent's tokens.
func (p Provider) Sign(ctx context.Context, req *http.Request, proto Protocol, body []byte) error {

	ctx = p.Via(ctx) // a sign-in refreshed on the way goes through its proxy
	// the agent's own headers the provider lists (PassHeaders), before an
	// account's signing, which has the last word on its own
	passed := p.passClientHeaders(ctx, req.Header)

	// OpenCode's gateway routes nothing that names no session; the user's
	// own header, below, still has the last word
	OpenCodeSession(req.Header, req.URL.String())
	if p.IsVertex() {
		// a Google token, which goes nowhere but the project's own address (a key,
		// nowhere but where the provider is asked)
		if base := p.vertexBase(); base == "" || !strings.HasPrefix(req.URL.String(), base+"/") {
			return fmt.Errorf("%s is asked only at Vertex AI, at its project's address", p.Name)
		}
		if p.Key != "" {
			// an API key (express mode), in the header Google's docs name
			req.Header.Set("x-goog-api-key", p.Key)
		} else {
			tok, err := p.vertexAccessToken(ctx)
			if err != nil {
				return err
			}
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	for k, v := range AuthHeaders(p, proto) {
		req.Header.Set(k, v)
	}
	if proto == Gemini && p.Key != "" && p.geminiBearerAt(req.URL) {
		// a relay's Gemini API that took the key as a Bearer token alone
		// after refusing it in x-goog-api-key (gemini_relay.go, #9764)
		req.Header.Del("x-goog-api-key")
		req.Header.Set("Authorization", "Bearer "+p.Key)
	}
	// The user's own headers ride on plain key+URL providers, after auth so
	// they can override a default when a gateway insists on a private scheme.
	// Written with the name as the user typed it — some gateways match
	// header names case-sensitively — in place of the same header in any
	// other case (PutUserHeader), so it is sent once, theirs.
	// A list the request has its own of (anthropic-beta) is added to, not
	// replaced: the user's betas go after those the agent asked.
	// ${sessionId} and ${threadId} in a value are the conversation's
	// (conversation.go).
	for k, v := range p.SentHeaders(ctx) {
		if slices.ContainsFunc(passed, func(n string) bool { return strings.EqualFold(n, k) }) {
			continue // the agent sent its own, which stands over the user's fixed one
		}
		if ListHeader(k) {
			MergeList(req.Header, k, v)
			continue
		}
		catalog.PutUserHeader(req.Header, k, v)
	}
	// a remote magpie is always sent its key as x-api-key, which no header
	// of the user's replaces: their Authorization (a proxy's) goes on
	// without taking the key away (remoteKey)
	if p.IsRemoteMagpie() && p.Key != "" {
		remoteKey(req.Header, p.Key)
	}
	// Bedrock with an AWS access key: signed last, over what is sent
	// (#7687)
	if p.SignsWithAccessKey() {
		return p.signAWS(req, body)
	}
	return nil
}

// ListHeader is a header whose value is a comma-separated list the request
// has its own of, which a provider's header of the same name adds to:
// anthropic-beta, the betas an agent asks on each request.
func ListHeader(name string) bool { return strings.EqualFold(name, "anthropic-beta") }

// MergeList writes name in h as the items h has under it, in any case,
// followed by those of add: comma-separated, each once, empty ones left
// out, under name as written.
func MergeList(h http.Header, name, add string) {
	var vals []string
	for _, k := range slices.Sorted(maps.Keys(h)) {
		if strings.EqualFold(k, name) {
			vals = append(vals, h[k]...)
			delete(h, k)
		}
	}
	var out []string
	for _, v := range append(vals, add) {
		for _, it := range strings.Split(v, ",") {
			if it = strings.TrimSpace(it); it != "" && !slices.Contains(out, it) {
				out = append(out, it)
			}
		}
	}
	if len(out) > 0 {
		h[name] = []string{strings.Join(out, ",")}
	}
}

// Retry is whether a request (sent) the backend refused with status and
// body is worth sending once more, the account having mended what it named.
func (p Provider) Retry(ctx context.Context, sent []byte, status int, body []byte) bool {

	return false

}

// Explain is the error a refusal is passed on as: msg, with what the
// user can do about it when the account knows.
func (p Provider) Explain(msg string, status int, body []byte) string {
	if hint := p.RefusalHint(status, body); hint != "" {
		// a key at Anthropic's own API out of its organization's credit
		// (anthropic_credit.go), or a ClinePass key Cline doesn't take
		// (ClineKeyHint)
		return msg + " — " + hint
	}

	return msg

}

// Prepare adjusts a request body the way the backend wants it.
func (p Provider) Prepare(body []byte) []byte {

	return body
}
