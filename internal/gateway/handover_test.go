package gateway

import (
	"context"
	"net"
	"testing"
	"time"
)

// serveOn starts s's ListenAndServe and waits for it to listen.
func listening(t *testing.T, s *Server) (stop context.CancelFunc, done <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan error, 1)
	go func() { ch <- s.ListenAndServe(ctx) }()
	deadline := time.Now().Add(10 * time.Second)
	for {
		s.lnMu.Lock()
		ln := s.ln
		s.lnMu.Unlock()
		if ln != nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("the gateway never listened")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return cancel, ch
}

func TestSameAddr(t *testing.T) {
	for _, tc := range []struct {
		ln   string
		addr string
		want bool
	}{
		{"127.0.0.1:3425", "127.0.0.1:3425", true},
		{"127.0.0.1:3425", "localhost:3425", true},
		{"127.0.0.1:3425", "127.0.0.1:3426", false},
		{"[::]:3425", "0.0.0.0:3425", true},
		{"0.0.0.0:3425", ":3425", true},
		{"0.0.0.0:3425", "127.0.0.1:3425", false},
		{"127.0.0.1:3425", "0.0.0.0:3425", false},
	} {
		a, err := net.ResolveTCPAddr("tcp", tc.ln)
		if err != nil {
			t.Fatal(err)
		}
		if got := sameAddr(a, tc.addr); got != tc.want {
			t.Errorf("sameAddr(%s, %s) = %v, want %v", tc.ln, tc.addr, got, tc.want)
		}
	}
}
