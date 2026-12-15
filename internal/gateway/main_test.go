package gateway

import (
	"context"
	"github.com/yetone/magpie/internal/coderun"
	"net/netip"
	"os"
	"testing"

	"github.com/yetone/magpie/internal/budget"
	"github.com/yetone/magpie/internal/gwbudget"
	"github.com/yetone/magpie/internal/gwmw"
	"github.com/yetone/magpie/internal/masking"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/routes"
	"github.com/yetone/magpie/internal/testenv"
)

func TestMain(m *testing.M) {
	if coderun.Helping() {
		os.Exit(coderun.Main())
	}
	serveRotation()
	masked = gwmw.Mask(masking.Masker{})
	limitsOn = gwbudget.Limit(budget.Limiter{})
	provider.LeaveOutSelf = false
	provider.OpenCodeGzipForTests(false)
	clientNames.look = func(context.Context, netip.Addr) string { return "" }
	appOfConn = func(netip.AddrPort, netip.AddrPort) string { return "" }
	keepRoutes = false
	guardHeldBodies()
	testenv.NoTestLog()
	os.Exit(heldWrittenAfter(testenv.RunIn(m, func(string) { testenv.Offline() })))
}

// The package's tests run as an isolated test binary: nothing the marker
// turns off (a CLI identity kept on disk, #1524) runs behind a test's back.
func TestRunsAsAnIsolatedTestBinary(t *testing.T) {
	if os.Getenv(testenv.Marker) == "" {
		t.Fatalf("TestMain left %s unset", testenv.Marker)
	}
}

var rotation []func()

// those of it off (withoutMasker, withoutMiddleware).
var masked func()

func withoutMasker(t *testing.T) {
	masked()
	t.Cleanup(func() { masked = gwmw.Mask(masking.Masker{}) })
}

func serveRotation() {
	for name, s := range routes.Builtin {
		rotation = append(rotation, routes.Register(name, s))
	}
}

func withoutRotation(t *testing.T) {
	for _, remove := range rotation {
		remove()
	}
	rotation = nil
	t.Cleanup(serveRotation)
}

var limitsOn func()

func withoutLimits(t *testing.T) {
	limitsOn()
	t.Cleanup(func() { limitsOn = gwbudget.Limit(budget.Limiter{}) })
}
