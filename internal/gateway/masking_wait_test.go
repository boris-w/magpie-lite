package gateway

import (
	"strings"
	"testing"
	"time"
)

// A masking begun as the rest of a request's wait ran out still says it
// waited for the local masking model, what the model was doing and how to
// send without it; and no longer that what the model read is kept, which
// held only for texts it had finished.
func TestUnroutedMsgSaysTheMaskingModel(t *testing.T) {
	on, busy := modelOn, modelBusy
	modelOn, modelBusy = func() bool { return true }, func() string { return "it is still loading" }
	t.Cleanup(func() { modelOn, modelBusy = on, busy })
	m := unroutedMsg(2*time.Minute, true)
	if !strings.Contains(m, "waiting for the local masking model") || !strings.Contains(m, "it is still loading") ||
		!strings.Contains(m, "turn it off in Settings") || strings.Contains(m, "without routing") || strings.Contains(m, "kept") {
		t.Fatalf("held for the model: %s", m)
	}
}

// With the model off, a request held while masked says it was held while
// masking, not that it waited for a model that isn't on.
func TestUnroutedMsgNamesTheModelOnlyWhenItIsOn(t *testing.T) {
	on := modelOn
	modelOn = func() bool { return false }
	t.Cleanup(func() { modelOn = on })
	if m := unroutedMsg(2*time.Minute, true); strings.Contains(m, "model") || !strings.Contains(m, "while masking it") {
		t.Fatalf("model off: %s", m)
	}
	if m := unroutedMsg(2*time.Minute, false); !strings.Contains(m, "without routing it to any provider") {
		t.Fatalf("not masking: %s", m)
	}
}
