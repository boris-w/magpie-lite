package usage

import (
	"slices"
	"sync"
	"time"
)

var codexUsedMemo struct {
	sync.Mutex
	path  string
	at    time.Time
	gen   int // counted up by codexUsedNew: a read begun before it is not kept
	all   []string
	byKey map[string][]string
}

// codexChoice reports whether r is a call to a model the user chose in
// Codex.
func codexChoice(r Record) bool {
	return r.Agent == "codex" && r.Kind == "" && !r.IsReported() && r.Requested != ""
}

// codexUsedNew has CodexUsed read again on its next call when Append writes
// a Codex call to a model it doesn't hold, for the call's key or at all.
func codexUsedNew(r Record) {
	if !codexChoice(r) {
		return
	}
	codexUsedMemo.Lock()
	defer codexUsedMemo.Unlock()
	// a list of 100 is full: a model past it waits for the minute
	isNew := func(l []string) bool { return len(l) < 100 && !slices.Contains(l, r.Requested) }
	if isNew(codexUsedMemo.all) || isNew(codexUsedMemo.byKey[r.CallerKeyID]) {
		codexUsedMemo.at = time.Time{}
		codexUsedMemo.gen++
	}
}
