package provider

import (
	"slices"

	"github.com/yetone/magpie/internal/catalog"
)

// Zen's free models on an OpenCode Go provider (CorrectRoad on X: "magpie
// 里面的 opencode go 为什么用不了 … 免费 hy4 和 deepseek 4.1 flash free").
// OpenCode itself shows Zen's free models (hy4-flash-free,
// deepseek-v4.1-flash-free, big-pickle …) to everyone, signed out, beside
// a Go subscription's models, so a Go user reads them as Go's. Go doesn't
// serve them: its own list has none of them, models.dev lists them under
// opencode (Zen), not opencode-go, and Go answers one 400 "Model is
// unavailable" or "Model hy4-flash-free isn't included in OpenCode Go"
// (plugins#1818). An OpenCode Go provider in magpie listed Go's models
// alone, so they couldn't be picked; one typed by hand went to Go first,
// and only its refusal sent it to Zen's free tier (RetryOpenCodeFreeOnZen).
//
// So an OpenCode Go key provider lists Zen's free models too, as models.dev
// has them at opencode (none it marks deprecated, none that gives no
// text), and asks them straight at Zen's free tier, as OpenCode asks
// them: at OpenCode 2's paths, dressed as OpenCode (gateway/zenfree.go),
// signed with the user's own key. Go's own free models
// (iceman-contributor-free) are Go's, asked on Go with the key.
//
// Which credential goes is OpenCode's rule (packages/core/src/plugin/
// provider/opencode.ts in 2.4.4): Zen is asked with "public" only when
// OpenCode holds no credential of the user's for it, no OPENCODE_API_KEY
// (models.dev's env for opencode and opencode-go alike), no OpenCode
// account signed in and no key saved for it. Captured from the 2.4.4
// binary on 2026-12-04 (testdata/opencode-2.4.4-credentials.json):
// signed out it sent deepseek-v4.1-flash-free "Bearer public"; with the
// key in OPENCODE_API_KEY, saved for OpenCode, or an account signed in,
// "Bearer <that key or token>", every other header the same. Free use
// signed out is counted per network (packages/app/src/session/composer/
// free-limit-panel.tsx), and past it Zen answers 429 FreeUsageLimitError,
// "subscribe to OpenCode Go to keep going": a Go subscriber's OpenCode,
// signed in, is asked with the subscriber's credential and goes on. magpie
// sent "public" in place of the user's Go key, so it was refused on a
// network where the user's own OpenCode was served (CorrectRoad on X:
// "OpenCode Go free usage limit has been reached" through magpie while
// OpenCode answered). A key Zen turns away as a key (401, 402, 403) is
// asked again signed out, with "public", as before (RetryZenFreePublic).

// ZenFreeOnGo says model, asked on p, is one of Zen's free models on an
// OpenCode Go provider: asked at Zen's free tier, with the user's key. It
// is one models.dev lists at Zen and neither models.dev nor Go's own list
// has at Go. A free model known nowhere is asked at Go, as before, and
// at Zen when Go turns it away (RetryOpenCodeFreeOnZen).
func (p Provider) ZenFreeOnGo(model string) bool {
	if !p.atOpenCodeGo() || !p.OpenCodeFree(model) {
		return false
	}
	if _, zen := catalog.PriceOf("opencode", model); !zen {
		return false
	}
	return len(p.liveByID(model)) == 0
}

// ZenFreeOnGoURL is where a request on proto that would go to Go's
// gateway at u goes at Zen's free tier: …/inference/go/openai/v1/chat/
// completions is …/inference/openai/v1/chat/completions. "" when u isn't
// Go's.
func ZenFreeOnGoURL(u string, proto Protocol) string {
	return openCodeGoToZenFree(u, proto)
}

// withZenFree is ms with Zen's free models added on an OpenCode Go key
// provider, after Go's own; ms itself for any other provider, or when the
// user lists only the models they add by hand.
func (p Provider) withZenFree(ms []catalog.Model) []catalog.Model {
	if p.openCodeCatalog() != "opencode-go" || p.ListsOff() {
		return ms
	}
	var add []catalog.Model
	for _, m := range catalog.ProviderShared("opencode") {
		if !zenFreeModel(m.ID) || catalog.Deprecated("opencode", m.ID) || !p.OpenCodeFree(m.ID) ||
			len(m.OutputModalities) > 0 && !slices.Contains(m.OutputModalities, "text") ||
			slices.ContainsFunc(ms, func(h catalog.Model) bool { return h.ID == m.ID }) {
			continue
		}
		m.Free = true
		add = append(add, m)
	}
	if len(add) == 0 {
		return ms
	}
	return append(slices.Clip(ms), add...)
}
