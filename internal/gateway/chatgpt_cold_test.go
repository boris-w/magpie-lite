package gateway

import (
	"testing"
	"time"
)

// A group's rules keep a ChatGPT conversation's effort through the same
// pause (keepsEffort): a lower pick then reads none of the cache back.
func TestChatGPTKeepsEffortPastFiveMinutes(t *testing.T) {
	at := time.Date(2026, 10, 27, 9, 0, 0, 0, time.UTC)
	tr := turnRule{effort: "high", at: at, answered: at, size: 40_000, cold: chatGPTCold}
	if !keepsEffort(tr, "low", 41_000, at.Add(12*time.Minute)) {
		t.Fatal("a ChatGPT conversation 12 minutes on dropped its effort")
	}
	if keepsEffort(tr, "low", 41_000, at.Add(chatGPTCold+time.Minute)) {
		t.Fatal("kept its effort past the ChatGPT backend's window")
	}
	tr.cold = 0
	if keepsEffort(tr, "low", 41_000, at.Add(6*time.Minute)) {
		t.Fatal("another vendor's conversation kept its effort past five minutes")
	}
}
