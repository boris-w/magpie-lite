package catalog

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestSyncHonorsContextLockWait verifies that when Sync is already in progress,
// a second caller waiting for the lock respects its context cancellation.
func TestSyncHonorsContextLockWait(t *testing.T) {
	// Acquire lock
	syncCh <- struct{}{}
	defer func() { <-syncCh }()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- Sync(ctx)
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context.DeadlineExceeded, got %v", err)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("Sync blocked past its context deadline; lock wait does not honour context")
	}
}
