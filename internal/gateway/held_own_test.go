package gateway

import (
	"strings"
	"testing"
)

// heldOf finds a goroutine by its id at the dump's start or after a
// blank line, never one whose id only begins the same, and strips what
// values the runtime writes.
func TestHeldOfFindsItsGoroutine(t *testing.T) {
	dump := "goroutine 12 [running]:\nmain.x(0x1)\n\t/a.go:1 +0x2\n\n" +
		"goroutine 1 [sync.Mutex.Lock, 2 minutes]:\nsync.(*Mutex).Lock(...)\n\t/go/sync/mutex.go:90\n" +
		"github.com/yetone/magpie/internal/gateway.(*Server).pick(0xc000123, {0x10, 0x2})\n\t/m/internal/gateway/x.go:7 +0x1c\n" +
		"created by net/http.(*Server).Serve in goroutine 9\n\t/go/net/http/server.go:3 +0x5\n"
	got := heldOf(dump, 1)
	if got.at != "gateway.(*Server).pick (sync.Mutex.Lock, 2 minutes)" {
		t.Fatalf("at %q", got.at)
	}
	if strings.Contains(got.stack, "0x") || !strings.Contains(got.stack, "/m/internal/gateway/x.go:7") || strings.Contains(got.stack, "main.x") {
		t.Fatalf("stack:\n%s", got.stack)
	}
	if heldOf(dump, 2).stack != "" || heldOf(dump, 13).stack != "" {
		t.Fatal("found a goroutine that isn't in the dump")
	}
}
