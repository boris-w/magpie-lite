package gateway

import (
	"context"
	"net/netip"
	"testing"
)

// publicNames has docs.example resolve to a public address, and
// intranet.test to one on the user's network.
func publicNames(t *testing.T) {
	t.Helper()
	was := lookupIP
	t.Cleanup(func() { lookupIP = was })
	lookupIP = func(_ context.Context, host string) ([]netip.Addr, error) {
		switch host {
		case "docs.example":
			return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
		case "intranet.test":
			return []netip.Addr{netip.MustParseAddr("10.1.2.3")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
}
