package gateway

import (
	"context"
	"testing"
	"time"
)

// A turn near its cap waits for the turns out on its account, not for a
// slot its own request already holds (handed it from another's queue).
func TestLaneIdleLeavesItsOwnSlot(t *testing.T) {
	var l lanes
	mine, ok := l.tryTake("acct", 0)
	if !ok {
		t.Fatal("no slot")
	}
	defer mine()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := l.idle(ctx, "acct", 1); err != nil {
		t.Fatalf("waited on its own slot: %v", err)
	}
	other, _ := l.tryTake("acct", 0)
	done := make(chan error, 1)
	go func() { done <- l.idle(ctx, "acct", 1) }()
	// it waits for a slot to come back: the channel it waits on is made
	waitFor(t, "idle waiting", func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.freed != nil
	})
	select {
	case err := <-done:
		t.Fatalf("went with another turn out: %v", err)
	default:
	}
	other()
	if err := <-done; err != nil {
		t.Fatalf("still waiting once the other came back: %v", err)
	}
	if _, ended, turns := l.out("acct"); ended.IsZero() || turns != 1 {
		t.Fatalf("ended %v, turns %d; want the other's return noted", ended, turns)
	}
}
