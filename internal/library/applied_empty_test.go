package library

import (
	"testing"
)

// A sync alone, with nothing in the library to give any agent, is writes
// nothing: every agent it looked at used to take an empty applied entry
// into library.json (#4247).
func TestSyncAloneLeavesNoEmptyApplied(t *testing.T) {
	sandbox(t)
	if _, err := Sync(); err != nil {
		t.Fatal(err)
	}
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	for id, a := range l.Applied {
		if a.empty() {
			t.Errorf("the sync left an empty applied entry for %s", id)
		}
	}
}
