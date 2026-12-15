package gateway

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

// refuseBind has ListenTCP refuse addr as in use while held is true, as a
// port another program, or a copy of the gateway's own old socket in a
// child being started, holds; it is put back when the test ends.
func refuseBind(t *testing.T, addr func() string, held *atomic.Bool) {
	real := ListenTCP
	t.Cleanup(func() { ListenTCP = real })
	ListenTCP = func(network, a string) (net.Listener, error) {
		if held.Load() && a == addr() {
			return nil, &net.OpError{Op: "listen", Net: network, Err: os.NewSyscallError("bind", syscall.EADDRINUSE)}
		}
		return real(network, a)
	}
}

// offLoopback is an address of this computer's, other than loopback, at
// which something takes a connection at port p, "" when none does. tried
// is false when the computer has no such address to try.
func offLoopback(p int) (at string, tried bool) {
	for _, ip := range hostIPs() {
		// a link-local IPv6 address needs its interface named to be dialled
		if ip.IsLinkLocalUnicast() {
			continue
		}
		tried = true
		a := net.JoinHostPort(ip.String(), strconv.Itoa(p))
		if c, err := net.DialTimeout("tcp", a, 2*time.Second); err == nil {
			c.Close()
			return a, true
		}
	}
	return "", tried
}

// #9050 (WSL, load 106): sharing turned off elsewhere, the bind on
// 127.0.0.1 was refused for a moment ("address already in use": a copy of
// the old socket in a child being started, or another program given the
// freed port), and Relisten put the gateway back on [::], shared. Sharing
// off ends with nothing taking connections off loopback, the bind refused
// or not; and the gateway listens on loopback once the port is free,
// without a change to wake it.
func TestSharingOffNeverStaysShared(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	s := New()
	ln, err := s.listen("0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	s.ln = ln
	defer func() {
		s.lnMu.Lock()
		s.ln.Close()
		s.lnMu.Unlock()
	}()
	p := ln.Addr().(*net.TCPAddr).Port
	st := settings.Load()
	st.Port, st.LAN = p, true
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	// the check sees a shared gateway, so its silence below means something
	if at, tried := offLoopback(p); tried && at == "" {
		t.Fatalf("shared on [::]:%d, but no address off loopback takes a connection", p)
	}
	loop := "127.0.0.1:" + strconv.Itoa(p)
	var held atomic.Bool
	held.Store(true)
	refuseBind(t, func() string { return loop }, &held)
	st.LAN = false
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	if err := s.Relisten(); err == nil {
		t.Fatal("moved to an address refused")
	}
	at := func() net.Addr {
		s.lnMu.Lock()
		defer s.lnMu.Unlock()
		return s.ln.Addr()
	}
	if a, _ := offLoopback(p); a != "" {
		t.Fatalf("sharing off, 127.0.0.1 refused: %s still takes connections (s.ln at %q)", a, at())
	}
	if listensAt(at(), "0.0.0.0:"+strconv.Itoa(p)) {
		t.Fatalf("sharing off, 127.0.0.1 refused: still listening on %s", at())
	}

	// the port is let go: the loop's next look listens on loopback, with
	// no look of its own for a day and no write to wake it
	held.Store(false)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); s.followSavedAddr(ctx, func() time.Duration { return 24 * time.Hour }) }()
	defer func() { cancel(); <-done }()
	for deadline := time.Now().Add(20 * time.Second); !listensAt(at(), loop); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("127.0.0.1:%d free again: listening on %q, want %s", p, at(), loop)
		}
	}
	conn, err := net.DialTimeout("tcp", loop, 5*time.Second)
	if err != nil {
		t.Fatalf("nothing answers at %s after the move: %v", loop, err)
	}
	conn.Close()
	if a, _ := offLoopback(p); a != "" {
		t.Fatalf("on loopback again, but %s takes connections", a)
	}
}

// A port changed with sharing turned off at once, the new port refused:
// the gateway isn't kept on the old port shared, the way a port change
// alone keeps it where it was.
func TestSharingOffWithAPortRefusedNeverStaysShared(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	s := New()
	ln, err := s.listen("0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	s.ln = ln
	defer func() {
		s.lnMu.Lock()
		s.ln.Close()
		s.lnMu.Unlock()
	}()
	p := ln.Addr().(*net.TCPAddr).Port
	st := settings.Load()
	st.Port, st.LAN = p, true
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	// another port, which the hook refuses: no real socket is needed
	p2 := p + 1
	if p2 > 65535 {
		p2 = p - 1
	}
	var held atomic.Bool
	held.Store(true)
	refuseBind(t, func() string { return "127.0.0.1:" + strconv.Itoa(p2) }, &held)
	st.Port, st.LAN = p2, false
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	if err := s.Relisten(); err == nil {
		t.Fatal("moved to an address refused")
	}
	if a, _ := offLoopback(p); a != "" {
		t.Fatalf("sharing off with port %d refused: %s still takes connections", p2, a)
	}
	s.lnMu.Lock()
	now := s.ln.Addr()
	s.lnMu.Unlock()
	if listensAt(now, "0.0.0.0:"+strconv.Itoa(p)) {
		t.Fatalf("sharing off with port %d refused: still listening on %s", p2, now)
	}
}

// The serving gateway, sharing turned off by hand while 127.0.0.1 is
// refused: it takes nothing off loopback, says it listens nowhere, and
// serves on loopback once the port is free, the server not ended by the
// wait.
func TestGatewayLeavesTheNetworkThoughLoopbackIsRefused(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	var (
		s     *Server
		port  string
		stop  context.CancelFunc
		done  <-chan error
		tries int
		held  atomic.Bool
	)
	var loop atomic.Value
	loop.Store("")
	refuseBind(t, func() string { return loop.Load().(string) }, &held)
	for {
		tries++
		_, port, _ = net.SplitHostPort(freeAddr(t))
		p, _ := strconv.Atoi(port)
		st := settings.Load()
		st.Port, st.LAN = p, true
		if err := settings.Save(st); err != nil {
			t.Fatal(err)
		}
		loop.Store("127.0.0.1:" + port)
		s = New()
		var err error
		if stop, done, err = listeningOrRefused(t, s); err == nil {
			break
		} else if !addrInUse(err) || tries == 5 {
			t.Fatalf("the gateway didn't listen on a freed port, try %d: %v", tries, err)
		}
	}
	defer func() { stop(); <-done }()
	p, _ := strconv.Atoi(port)
	at := func() net.Addr {
		s.lnMu.Lock()
		defer s.lnMu.Unlock()
		return s.ln.Addr()
	}
	for deadline := time.Now().Add(20 * time.Second); !listensAt(at(), "0.0.0.0:"+port); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("shared: listening on %q, want 0.0.0.0:%s", at(), port)
		}
	}
	held.Store(true)
	b, err := os.ReadFile(settings.Path())
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "lan")
	b, _ = json.Marshal(m)
	if err := os.WriteFile(settings.Path(), b, 0o600); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); !s.isOffline(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("sharing turned off by hand, 127.0.0.1 refused: still listening on %q", at())
		}
	}
	if a, _ := offLoopback(p); a != "" {
		t.Fatalf("sharing off, 127.0.0.1 refused: %s still takes connections", a)
	}
	if l, ok := ReadListening(); ok {
		t.Errorf("listening nowhere, but gateway.json says %+v", l)
	}
	if a := s.Addr(); a != "" {
		t.Errorf("listening nowhere, but Addr says %q", a)
	}
	held.Store(false)
	want := "127.0.0.1:" + port
	for deadline := time.Now().Add(20 * time.Second); !listensAt(at(), want); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("127.0.0.1:%s free again: listening on %q, want %s", port, at(), want)
		}
	}
	// the same server answers there: the wait didn't end it
	c := &http.Client{Timeout: 10 * time.Second}
	resp, err := c.Get("http://" + want + "/")
	if err != nil {
		t.Fatalf("on %s again, but no answer: %v", want, err)
	}
	resp.Body.Close()
	if l, ok := ReadListening(); !ok || l.Addr != want {
		t.Errorf("gateway.json says %+v %v, want %s", l, ok, want)
	}
}

func TestWider(t *testing.T) {
	for _, c := range []struct {
		was, to string
		want    bool
	}{
		{"[::]:3425", "127.0.0.1:3425", true},
		{"0.0.0.0:3425", "127.0.0.1:3426", true},
		{"192.168.1.5:3425", "127.0.0.1:3425", true},
		{"127.0.0.1:3425", "0.0.0.0:3425", false},
		{"127.0.0.1:3425", "192.168.1.5:3425", false},
		{"[::]:3425", "0.0.0.0:3426", false},
		{"192.168.1.5:3425", "192.168.1.5:3426", false},
		{"[::1]:3425", "127.0.0.1:3425", false},
		{"[::]:3425", "localhost:3425", true},
		{"", "127.0.0.1:3425", true},
	} {
		if got := wider(c.was, c.to); got != c.want {
			t.Errorf("wider(%q, %q) = %v, want %v", c.was, c.to, got, c.want)
		}
	}
}
