package update

import (
	"testing"
	"time"
)

// shortWaits has moveIn and moveAside give up on a file held for good
// at once.
func shortWaits(t *testing.T) {
	was, held := asideWaits, heldFor
	asideWaits, heldFor = []time.Duration{time.Millisecond}, 0
	t.Cleanup(func() { asideWaits, heldFor = was, held })
}
