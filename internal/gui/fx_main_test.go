package gui

import (
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/fx"
	"github.com/yetone/magpie/internal/testenv"
)

// No live currency or news requests during tests.
func TestMain(m *testing.M) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		addr := l.Addr().String()
		l.Close() // refused at once from here on
		fx.SetRateURL("http://" + addr + "/")
		os.Setenv("MAGPIE_NOTES_FEED", "http://"+addr+"/") // no test asks the site for notes
	}
	testenv.NoTestLog() // #8401
	os.Exit(testenv.RunIn(m, func(string) { testenv.Offline() }))
}

func TestStaysOffTheNetwork(t *testing.T) {
	tr, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Fatalf("http.DefaultTransport is a %T, not the *http.Transport testenv.Offline guards", http.DefaultTransport)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	conn, err := tr.DialContext(ctx, "tcp", "192.0.2.1:443")
	if err == nil {
		conn.Close()
		t.Fatal("dialed 192.0.2.1: the package's tests reach the network")
	}
	if !strings.Contains(err.Error(), "tests stay off the network") {
		t.Fatalf("expected testenv to block the request, got %v", err)
	}
}
