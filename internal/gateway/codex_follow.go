package gateway

import (
	"net/http"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/access"
)

// Codex's side calls ask for one of Codex's own models by its bare name,
// whatever the conversation is on: its memories are written on
// gpt-6-luna and gpt-6.1-terra (gpt-5.6-luna and gpt-5.6-terra before
// Codex 0.167.0), its auto-review runs on
// codex-auto-review. With the conversation on one of magpie's models
// beside Codex's ChatGPT sign-in, each of those went to that ChatGPT
// account rather than where the user had routed Codex (cybercaius on
// Discord). With nothing set for them, the memories follow the session:
// they go on the model the conversation's own turns go on, when that is
// one of magpie's (servedSession; started with a turn, after that turn:
// codexMemorySession), as the app's titles,
// descriptions, summaries and composer predictions do (codexSideTo). The auto-review follows it when set to
// (settings.CodexAutoReviewSession, which codexcat writes into each of
// magpie's entries); left to Codex it stays on codex-auto-review, which a
// ChatGPT sign-in runs free (#1593).

// codexLeadsCap bounds how many conversations codexLeads keeps.
const codexLeadsCap = 512

// codexLeads is the model each Codex conversation's own turns last went
// on, by its thread id, and the one any of them last went on, by the
// gateway key it came with.
type codexLeads struct {
	mu     sync.Mutex
	thread map[string]codexLead
	last   map[string]codexLead
	// next is closed, and replaced, when any conversation's own turn
	// comes (codexSideSession waits on it)
	next chan struct{}
}

type codexLead struct {
	model string
	at    time.Time
}

// saw notes a turn of a Codex conversation's own (no call kind) on model.
func (l *codexLeads) saw(r *http.Request, kind, model string) {
	if kind != "" || model == "" {
		return
	}
	key := access.Caller(r.Context()).KeyID
	thread := sessionOf(r.Header)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.thread == nil {
		l.thread, l.last = map[string]codexLead{}, map[string]codexLead{}
	}
	l.last[key] = codexLead{model: model, at: time.Now()}
	if l.next != nil {
		close(l.next)
		l.next = nil
	}
	if thread == "" {
		return
	}
	if _, ok := l.thread[thread]; !ok && len(l.thread) >= codexLeadsCap {
		oldest, at := "", time.Time{}
		for id, v := range l.thread {
			if oldest == "" || v.at.Before(at) {
				oldest, at = id, v.at
			}
		}
		delete(l.thread, oldest)
	}
	l.thread[thread] = codexLead{model: model, at: time.Now()}
}
