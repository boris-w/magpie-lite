package gateway

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// codexHolds are the ChatGPT accounts Codex's turns are relayed on as they
// came (codexUpstreamOn: Codex's own sign-in, or the account a compaction
// goes to) that ChatGPT refused with a 429 naming when they are back. The
// accounts loop rests and holds its own (timedHeld); a relayed turn has no
// candidate to rest, so it is held here: hsjzg58958 on X, an account
// limited for 300 seconds was asked again every time Codex tried again,
// till ChatGPT flagged it. Keyed by the account's user, lower case; a
// model the backend said is overloaded is held alone, under the user and
// the model (codexOverKey, noteCodexOverload).
var codexHolds struct {
	sync.Mutex
	m map[string]codexHold
	// over: each such model's overloads in a row (restOverload's ladder)
	over map[string]slowRun
}

// codexHold is a refusal given again without asking until it ends.
type codexHold struct {
	until  time.Time
	status int
	why    string // failRate, failQuota, failCredit or "overloaded"
	body   []byte // as ChatGPT said it, for Codex to show as it would
	ctype  string
	codex  http.Header // its x-codex-* windows, which Codex reads beside it
}

// liftCodexHold ends user's hold out of its allowance or credits: a reset
// spent for it, or its window started again (restarted). A rate limit's
// stands: a new window says nothing of it.
func liftCodexHold(user string) {
	codexHolds.Lock()
	defer codexHolds.Unlock()
	who := strings.ToLower(user)
	if h, ok := codexHolds.m[who]; ok && h.why != failRate {
		delete(codexHolds.m, who)
	}
}
