package usage

import (
	"testing"
	"time"
)

// A provider's list is read once a minute at most, however many rows ask.
func TestListedNamesReadOnceAMinute(t *testing.T) {
	n := 0
	old := listedModels
	listedModels = func(string) map[string]string { n++; return map[string]string{"qfmodel": "Qwen3.8-Flash"} }
	forgetListed()
	t.Cleanup(func() { listedModels = old; forgetListed() })
	for range 1000 {
		ListedAs("qoder", "qfmodel", "Qwen3.8-Flash")
	}
	if n != 1 {
		t.Fatalf("read the list %d times", n)
	}
	listed.Lock()
	e := listed.by["qoder"]
	e.at = time.Now().Add(-listedFor - time.Second)
	listed.by["qoder"] = e
	listed.Unlock()
	ListedAs("qoder", "qfmodel", "Qwen3.8-Flash")
	if n != 2 {
		t.Fatalf("a list a minute old wasn't read again (%d reads)", n)
	}
}
