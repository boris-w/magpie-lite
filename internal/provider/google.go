package provider

// Google's subscriptions: Gemini CLI's and Antigravity's Google sign-ins.
// Both are served by Google's Code Assist backend (cloudcode-pa), which
// speaks Gemini's API wrapped in an envelope of its own, under a Google
// Cloud project Code Assist gives the account. magpie signs in with each
// app's own OAuth client, keeps the tokens in logins.json and refreshes
// them in memory; Gemini CLI's own sign-in (~/.gemini/oauth_creds.json) is
// read, never written. The gateway speaks the envelope (gateway/codeassist.go).
//
// Google no longer serves Gemini CLI's sign-in to individuals: only a Code
// Assist Standard or Enterprise account, with a Google Cloud project of
// its own, gets an answer. Antigravity's serves individuals, but Google
// may suspend an account it sees used outside Antigravity.

import (
	"slices"
	"strings"
	"time"
)

// CodeAssist is Google's Code Assist API, which magpie only speaks
// upstream, to a Gemini CLI or Antigravity account. Not in Protocols: no
// other provider serves it.
const CodeAssist Protocol = "codeassist"

// Google's endpoints; vars so tests can point them elsewhere.
var (
	googleAuthorizeURL    = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenURL        = "https://oauth2.googleapis.com/token"
	googleUserInfoURL     = "https://www.googleapis.com/oauth2/v2/userinfo?alt=json"
	codeAssistProd        = "https://cloudcode-pa.googleapis.com"
	codeAssistDaily       = "https://daily-cloudcode-pa.googleapis.com"
	antigravityVersionURL = "https://antigravity-hub-auto-updater-974169037036.us-central1.run.app/manifest/latest-arm64-mac.yml"
)

// versioned is whether a quota group's name says a version, a model's
// group ("Gemini 4 Argon"), not a family's ("Gemini", "Claude & GPT").
func versioned(pool string) bool { return strings.ContainsAny(pool, "0123456789") }

// modelSpan is the window fetchAvailableModels gives a model of
// Antigravity's, its 5 hours, which its window leaves without a Span.
const modelSpan = 5 * time.Hour

// PooledWindows are ws as a page of text shows them: a pool's own windows,
// named with their pool ("Gemini · 7 days"), in place of the per-model
// windows drawing on it; ws as it is when it has no pool. A model's window
// goes only for a pool window of its span: one whose pool has only its
// 7 days stays, the 5 hours it reads being the only ones to be had (#745).
func PooledWindows(ws []QuotaWindow) []QuotaWindow {
	if !slices.ContainsFunc(ws, func(w QuotaWindow) bool { return w.Pool != "" && w.Model == "" }) {
		return ws
	}
	span := func(w QuotaWindow) time.Duration {
		if w.Span == 0 && w.Model != "" {
			return modelSpan
		}
		return w.Span
	}
	pooled := func(m QuotaWindow) bool {
		return slices.ContainsFunc(ws, func(w QuotaWindow) bool {
			return w.Pool == m.Pool && w.Model == "" && w.Span == span(m)
		})
	}
	var out []QuotaWindow
	for _, w := range ws {
		switch {
		case w.Pool == "":
			out = append(out, w)
		case w.Model == "":
			w.Name = w.Pool + " · " + w.Name
			out = append(out, w)
		case !pooled(w):
			out = append(out, w)
		}
	}
	return out
}
