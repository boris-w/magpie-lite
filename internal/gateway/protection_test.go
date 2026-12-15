package gateway

import (
	"testing"
)

func restingNow(t *testing.T) []string {
	t.Helper()
	restingUntil.Lock()
	defer restingUntil.Unlock()
	var out []string
	for k := range restingUntil.m {
		out = append(out, k)
	}
	return out
}

func TestProtectionBreakOffDoesNotRest(t *testing.T) {
	if lateRests("response protection is unavailable") {
		t.Error("a reply broken off with the backend's refusal of the request rests its account")
	}
	if !lateRests("Unable to reach the model provider") {
		t.Error("a vendor failing mid-reply no longer rests")
	}
}
