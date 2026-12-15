package provider

// PLUGIN-SERVED (see AGENTS.md): WorkBuddy ("workbuddy") and WorkBuddy AI
// ("workbuddy-ai") are retired built-in subscriptions served by their
// plugin, @magpie-community/opencode-workbuddy-auth, moved or not. Their
// built-in sign-in, models, requests and usage are gone; what is left here
// reads the built-in accounts for the move (migrate_workbuddy.go), checks
// the plugin's accounts in (workbuddy_checkin.go), and tells a restricted
// account's refusal (WBRestricted). A fix belongs in the plugin
// (github.com/magpie-community/plugins, packages/workbuddy), with the
// movers' min raised in internal/provider/migrate_workbuddy.go.

// A WorkBuddy subscription is Tencent's CodeBuddy plan, which WorkBuddy
// (its desktop app, packaged from CodeBuddy Code) signs in to. WorkBuddy's
// own account is read from its auth store, <shared
// data>/auth/workbuddy-desktop.info (plain JSON while credential protection
// is off, which it is by default), and changed only when the user switches
// the app to another of its sign-ins (wb_appswitch.go); accounts magpie
// signed in keep their tokens in logins.json.
//
// WorkBuddy AI, the international build (www.workbuddy.ai, the CodeBuddy
// plan sold at www.codebuddy.ai), is its own subscription, workbuddy-ai: the
// same API at its own endpoint, and its own account file
// (workbuddy-desktop-ai.info) beside the other. A wbSite is which of the two
// an account belongs to.

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/lazyre"
)

// Where WorkBuddy's plan is; vars so tests can point them elsewhere.
var (
	wbEndpoint = "https://copilot.tencent.com"
	// wbAIEndpoint is WorkBuddy AI's, the international build's.
	wbAIEndpoint = "https://www.workbuddy.ai"
	// wbUAVersion is the WorkBuddy desktop version the User-Agent carries.
	// copilot.tencent.com's gateway rejects a request whose User-Agent it
	// doesn't recognise with code 10085 ("请求不合法"), so every call to it —
	// chat and billing alike — must go out as WorkBuddy/<version>.
	wbUAVersion = "5.5.6"
)

// wbSite is one WorkBuddy build: the Chinese one or WorkBuddy AI.
type wbSite struct {
	id, name, website string
	authID            string  // its account file, <authID>.info
	platform          string  // what its sign-in says it is
	endpoint          *string // its API root
}

var (
	wbCN = &wbSite{id: "workbuddy", name: "WorkBuddy", website: "https://www.codebuddy.cn",
		authID: "workbuddy-desktop", platform: "workbuddy", endpoint: &wbEndpoint}
	wbAI = &wbSite{id: WorkBuddyAIID, name: "WorkBuddy AI", website: "https://www.workbuddy.ai",
		authID: "workbuddy-desktop-ai", platform: "workbuddy-ai", endpoint: &wbAIEndpoint}
)

// WorkBuddyAIID is WorkBuddy AI's subscription, the international build's.
const WorkBuddyAIID = "workbuddy-ai"

// ---- WorkBuddy's own account --------------------------------------------------

// ---- the accounts -------------------------------------------------------------

// WBRestrictedHint is what magpie adds to WorkBuddy's 403 code 11140
// "request illegal" (#1849), whose displayMsg says "Your account has been
// restricted due to unusual activity": the account, not the request, is
// out until WorkBuddy lifts the restriction, which its appeal asks for.
// The gateway reads it as the account restricted (failRestricted), the
// plugin adds the same words, and the Routing page says it apart.
const WBRestrictedHint = "WorkBuddy restricted this account for unusual activity; it stays out until WorkBuddy lifts that, which an appeal (Submit feedback in WorkBuddy) asks for"

// ZCodeRestrictedHint is what the ZCode plugin (0.1.27 on) adds to the
// Start Plan's 405 code 3012, "request has been blocked due to unusual
// activity": ZCode's risk control blocked the account, ZCode's own app
// included (plugins#348), until ZCode support lifts it. The gateway reads
// it as the account restricted (failRestricted), and the Routing page says
// it apart.
const ZCodeRestrictedHint = "ZCode's risk control blocked this account for unusual activity (code 3012); it rests, and the group's other providers are used. If the ZCode app fails on this account too, only ZCode support can lift the block"

// wbRestrictedWords are the restriction as WorkBuddy's 11140 words it in
// its displayMsg and displayTips: English, Simplified and Traditional
// Chinese.
var wbRestrictedWords = lazyre.New(`(?i)account has been restricted due to unusual activity|账号存在异常行为|帳號存在異常行為`)

// wbRestrictedCode is WorkBuddy's code for an account it restricted.
const wbRestrictedCode = 11140

// WBRestricted says body is WorkBuddy's refusal of a restricted account:
// its code 11140 (top level, or under data or error, as a number or a
// string), or its displayMsg's words. Only for a WorkBuddy answer: another
// vendor's 11140 is its own.
func WBRestricted(status int, body []byte) bool {
	if status < 400 {
		return false
	}
	var v map[string]any
	if json.Unmarshal(body, &v) == nil {
		codes := []any{v["code"]}
		for _, k := range []string{"data", "error"} {
			if in, ok := v[k].(map[string]any); ok {
				codes = append(codes, in["code"])
			}
		}
		for _, c := range codes {
			switch c := c.(type) {
			case float64:
				if c == wbRestrictedCode {
					return true
				}
			case string:
				if c == strconv.Itoa(wbRestrictedCode) {
					return true
				}
			}
		}
	}
	return wbRestrictedWords.Match(body)
}

// ---- tokens -------------------------------------------------------------------

// ---- WorkBuddy's API ----------------------------------------------------------

// textOnly marks the models of ms whose images w drops as taking none,
// whatever WorkBuddy's config says: WorkBuddy AI's GLM models. On
// 2026-10-13, with a real WorkBuddy AI account (Yirasumi on Discord),
// www.workbuddy.ai's /v3/config marked every model supportsImages: true,
// but a chat to glm-5.3-flash, glm-5.3 or glm-5.2 came back saying
// "[System reminder: the current model does not support images. Content
// filtered. ...]": the server had taken the image out. Its other models
// (deepseek-v4.1-flash, kimi, gemini, grok, gpt) read them, and WorkBuddy
// (China)'s glm-5.3-flash does too, so this is WorkBuddy AI's GLM family
// alone. Said text-only, magpie's image-describing model reads the image
// for them; a user's own answer (settings' ModelImages) still wins over
// this, in entryFor. ms is not changed; the result is a copy.
func (w *wbSite) textOnly(ms []catalog.Model) []catalog.Model {
	if w.id != WorkBuddyAIID {
		return ms
	}
	out := slices.Clone(ms)
	for i := range out {
		if strings.HasPrefix(out[i].ID, "glm-") {
			no := false
			out[i].Images, out[i].ImageInput = false, &no
		}
	}
	return out
}
