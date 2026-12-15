package gateway

import (
	"context"
	"testing"
	"time"
)

func forgetLifts(t *testing.T) {
	t.Helper()
	clear := func() {
		restingUntil.Lock()
		restingUntil.lifted = map[string]time.Time{}
		restingUntil.Unlock()
	}
	clear()
	t.Cleanup(clear)
}

// A rest lifted before its time is told to the Routing page, wherever it
// was lifted: the trace says when, by the rest's key, and a page waiting
// on the trace hears of it at once though no route changed. Before, the
// page kept showing the routes' old 429 until magpie restarted.
func TestTryNowToldToTheRoutingPage(t *testing.T) {
	forgetSinks(t)
	forgetLifts(t)
	s := New()
	key := "fakeco#8a197f6f60"
	restingUntil.Lock()
	restingUntil.m[key] = time.Now().Add(10 * time.Minute)
	restingUntil.m[key+"/m1"] = time.Now().Add(10 * time.Minute)
	restingUntil.Unlock()

	st := s.Trace(context.Background(), 0, 0)
	if len(st.Lifted) != 0 {
		t.Fatalf("lifted before any lift: %v", st.Lifted)
	}
	seq := st.Seq

	woke := make(chan TraceState, 1)
	go func() { woke <- s.Trace(context.Background(), seq, time.Minute) }()
	// the waiter is waiting once it made the wake channel
	for {
		s.trace.mu.Lock()
		w := s.trace.wake != nil
		s.trace.mu.Unlock()
		if w {
			break
		}
		time.Sleep(time.Millisecond)
	}
	before := time.Now()
	s.Unrest(key)
	select {
	case st = <-woke:
	case <-time.After(30 * time.Second):
		t.Fatal("a page waiting on the trace didn't hear of the lift")
	}
	if at, ok := st.Lifted[key]; !ok || at.Before(before) {
		t.Fatalf("trace lifted %v, want %s at or after %s", st.Lifted, key, before)
	}
	if st.Seq <= seq {
		t.Fatalf("seq %d, not past %d", st.Seq, seq)
	}
	// read again from where it is, it doesn't wake on the same lift
	if again := s.Trace(context.Background(), st.Seq, 0); again.Seq != st.Seq {
		t.Fatalf("seq moved without a change: %d to %d", st.Seq, again.Seq)
	}

	// UnrestAll tells each model's rest too
	s.UnrestAll(key)
	st = s.Trace(context.Background(), 0, 0)
	if _, ok := st.Lifted[key+"/m1"]; !ok {
		t.Fatalf("UnrestAll: lifted %v, want %s/m1", st.Lifted, key)
	}
}

// A quota rest lifted when the account's windows renewed is told too.
func TestRenewedToldToTheRoutingPage(t *testing.T) {
	forgetSinks(t)
	forgetLifts(t)
	key := "codex@a@x.com"
	restingUntil.Lock()
	restingUntil.m[key] = time.Now().Add(time.Hour)
	restingUntil.note[key] = Rest{Why: failQuota, agent: "codex", user: "a@x.com", Key: key}
	restingUntil.Unlock()
	renewed("codex", "A@x.com")
	if _, ok := liftedRests()[key]; !ok {
		t.Fatalf("renewed: lifted %v, want %s", liftedRests(), key)
	}
}
