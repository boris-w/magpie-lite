package provider

import (
	"time"
)

// offClock is the time a stop is measured against; a test holds it.
var offClock = time.Now

// offDueAt says a timed stop saved as until (RFC 3339, "" for none) is
// over at now, a key's (key_off_until.go).
func offDueAt(until string, now time.Time) bool {
	if until == "" {
		return false
	}
	at, err := time.Parse(time.RFC3339, until)
	return err != nil || !now.Before(at)
}

// offUntilAt is a saved timed stop's time, nil for none or one that
// doesn't read.
func offUntilAt(until string) *time.Time {
	if until == "" {
		return nil
	}
	at, err := time.Parse(time.RFC3339, until)
	if err != nil {
		return nil
	}
	return &at
}
