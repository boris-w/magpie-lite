package provider

import (
	"testing"
	"time"
)

// holdOffClock holds the clock a timed stop is measured against at *now.
func holdOffClock(t *testing.T, now *time.Time) {
	t.Helper()
	old := offClock
	offClock = func() time.Time { return *now }
	t.Cleanup(func() { offClock = old })
}
