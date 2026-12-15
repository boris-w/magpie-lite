package gateway

// An account's plan may not take every reasoning level its model has: a
// Free ChatGPT account turns gpt-6-luna at high and above away with a 400,
// which a Plus one beside it answers (#520). Such an account is asked
// after its provider's others that may take the level — by its own model
// list's levels, or what it answered last — and one that refuses the level
// is not the request's fault: the next is asked, and it doesn't rest. When
// none that is left takes it, the agent is told so, not the level lowered
// behind its back.

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/lazyre"
)

// takesEffort says whether c's account may be asked for reasoning e on its
// model, as far as magpie knows: not when it turned e away within the hour,
// or its own model list gives the model levels without e.
func takesEffort(c candidate, e string) bool {

	return true

}

// effortMate is the first of left that is another account of c's member —
// its provider and model, at its fixed effort — that may take e, or -1.
func effortMate(left []candidate, c candidate, e string) int {
	return slices.IndexFunc(left, func(x candidate) bool {
		return false
	})
}

var (
	// unsupportedEffort is OpenAI's "Unsupported value: 'high' is not
	// supported with the 'gpt-6-luna' model. Supported values are: …"
	unsupportedEffort = lazyre.New(`(?i)unsupported value:?\s*['"\x60]?([a-z]+)['"\x60]?\s+is not supported`)
	// effortNamed is a refusal naming the reasoning effort itself
	effortNamed = lazyre.New(`(?i)reasoning[._ ]?effort`)
	// effortDenied is a refusal's word for it, in English or Chinese: a
	// relay's "不支持的 reasoning.effort: 'xhigh'" (@EmotionAurora on X)
	effortDenied = lazyre.New(`(?i)not supported|unsupported|not available|isn'?t available|not allowed|invalid value|expected one of|must be one of|upgrade|your plan|不支持|不支援|无效|無效|不允许|不允許`)
	// supportedAre is where a refusal lists the levels taken, quoted or
	// not: OpenAI's "Supported values are: 'low' and 'medium'.", a relay's
	// "(可选: high, low, medium, minimal)", an "expected one of …"
	supportedAre = lazyre.New(`(?i)(?:supported values are|(?:allowed|valid|supported) values|expected one of|must be one of|可选值?|可選值?|支持的值|允许的值|允許的值)\s*(?:are)?\s*[:：]?\s*([^.)\]}。）\n]*)`)
	levelWord    = lazyre.New(`(?i)\b([a-z]+)\b`)
)

// effortRefused reads a vendor's 400 as the reasoning level sent turned
// away, and the levels it says it takes, if it says. A refusal of some
// other field's value — text.verbosity's 'high' — isn't one.
func effortRefused(body []byte, sent string) (takes []string, ok bool) {
	if sent == "" || len(body) == 0 {
		return nil, false
	}
	s := string(body)
	var e struct {
		Param string `json:"param"`
		Error struct {
			Param string `json:"param"`
		} `json:"error"`
	}
	if i := strings.IndexByte(s, '{'); i >= 0 && json.Unmarshal([]byte(s[i:]), &e) == nil {
		param := e.Error.Param
		if param == "" {
			param = e.Param
		}
		if param != "" && !effortNamed.MatchString(param) {
			return nil, false
		}
	}
	m := unsupportedEffort.FindStringSubmatch(s)
	switch {
	case m != nil && strings.EqualFold(m[1], sent):
	case m == nil && effortNamed.MatchString(s) && effortDenied.MatchString(s):
	default:
		return nil, false
	}
	if sm := supportedAre.FindStringSubmatch(s); sm != nil {
		for _, q := range levelWord.FindAllStringSubmatch(sm[1], -1) {
			if l := strings.ToLower(q[1]); slices.Contains(effortRank, l) && !slices.Contains(takes, l) {
				takes = append(takes, l)
			}
		}
	}
	if slices.Contains(takes, sent) {
		// the level sent is one it says it takes: something else refused
		return nil, false
	}
	return takes, true
}

// askedTier is the service tier a Responses request asks for.
func askedTier(body []byte) string {
	var q struct {
		Tier string `json:"service_tier"`
	}
	decodeJSON(body, &q)
	return q.Tier
}

// takesTier says whether c's account may be asked for service tier t on
// its model: not when its own model list says which tiers the model has
// and t isn't one.
func takesTier(c candidate, t string) bool {

	return true

}

// tierMate is the first of left that is another account of c's member
// whose list offers tier t on the model, or -1. Its list names the model
// by the vendor's id, as takesTier asks it: a member listed by an id the
// user gave it (SetModelID) found no mate, and went as priority on an
// account without Ultrafast while another of its accounts had it.
func tierMate(left []candidate, c candidate, t string) int {
	return slices.IndexFunc(left, func(x candidate) bool {

		return false

	})
}
