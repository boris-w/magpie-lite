package provider

import (
	"context"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/netproxy"
)

// dialsOut has magpie's own requests go as netproxy.Install has them, and
// tells every host dialed that isn't this machine's, never dialing it.
func dialsOut(t *testing.T) func() []string {
	t.Helper()
	var mu sync.Mutex
	var out []string
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.Proxy = netproxy.Func
	dial := (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	base.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if host, _, _ := net.SplitHostPort(addr); host != "127.0.0.1" && host != "::1" && host != "localhost" {
			mu.Lock()
			out = append(out, addr)
			mu.Unlock()
			return nil, &net.OpError{Op: "dial", Net: network, Err: net.UnknownNetworkError("test: no network")}
		}
		return dial(ctx, network, addr)
	}
	oldT, oldC := http.DefaultTransport, http.DefaultClient.Transport
	http.DefaultTransport, http.DefaultClient.Transport = base, netproxy.Dispatch(base)
	t.Cleanup(func() {
		http.DefaultTransport, http.DefaultClient.Transport = oldT, oldC
		base.CloseIdleConnections()
	})
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), out...)
	}
}
