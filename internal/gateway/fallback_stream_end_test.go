package gateway

import (
	"testing"
)

// TestHoldSeeAllocatesNothing: an event's write is read with no
// allocation; tail and write were copied to the heap on every write.
func TestHoldSeeAllocatesNothing(t *testing.T) {
	ev := []byte("data: {\"id\":\"c1\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"Hello there, how are you today?\"}}]}\n\n")
	h := &holdWriter{}
	if n := testing.AllocsPerRun(100, func() { h.see(ev) }); n != 0 && !raceOn {
		t.Fatalf("%.0f allocations a write, want 0", n)
	}
	if h.ended {
		t.Fatal("a content chunk ended the stream")
	}
}
