package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Nothing is relayed by a magpie that serves the gateway itself (its own
// hooks were told), nor by one not asked to (a test binary, a library
// use); and only a program on this computer is heard.
func TestReadingRelayedOnlyBesideTheGateway(t *testing.T) {
	fresh(t)
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.Method+" "+r.URL.Path)
		mu.Unlock()
		w.Write([]byte(`{"models":["m-1"]}`))
	}))
	defer srv.Close()
	t.Setenv("MAGPIE_ADDR", strings.TrimPrefix(srv.URL, "http://"))
	t.Cleanup(func() { tellOwner.Store(false) })
	tell := func() []string {
		t.Helper()
		mu.Lock()
		got = nil
		mu.Unlock()
		relayTold("renewed", "plugin:x", "me@example.com")
		relayEased("plugin:x", "me@example.com", func(string) bool { return true })
		if !ToldOwner(10 * time.Second) {
			t.Fatal("never told in 10s")
		}
		mu.Lock()
		defer mu.Unlock()
		return got
	}
	tellOwner.Store(false)
	if g := tell(); len(g) != 0 {
		t.Fatalf("not asked to, relayed %v", g)
	}
	tellOwner.Store(true)
	servingHere.Add(1)
	g := tell()
	servingHere.Add(-1)
	if len(g) != 0 {
		t.Fatalf("serving the gateway itself, relayed %v", g)
	}
	if g := tell(); len(g) != 3 {
		t.Fatalf("beside the gateway, relayed %v; want renewed, then eased's GET and POST", g)
	}
	t.Setenv(testSandbox, "set")
	tellOwner.Store(false)
	TellOwner()
	if tellOwner.Load() {
		t.Fatal("TellOwner turned the relay on in a test binary, at the user's own magpie's address")
	}

	h := New().Handler()
	for _, m := range []string{"GET", "POST"} {
		r := httptest.NewRequest(m, ToldPath+"?agent=a&user=u", strings.NewReader(`{"told":"renewed","agent":"a","user":"u"}`))
		r.RemoteAddr = "192.0.2.7:4000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code == http.StatusOK {
			t.Errorf("%s %s from another computer: %d %s", m, ToldPath, w.Code, w.Body)
		}
	}
}

// #9848: ToldOwner waits while readings start relays beside it, as a
// command's last readings do, and a wait that gave up leaves nothing
// behind for the next one. A sync.WaitGroup took a relay started from
// none during a Wait, which -race reported on CI.
func TestToldOwnerWaitsBesideRelaysStarting(t *testing.T) {
	fresh(t)
	hold := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v struct{ User string }
		json.NewDecoder(r.Body).Decode(&v)
		if v.User == "held@example.com" {
			<-hold
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	t.Setenv("MAGPIE_ADDR", strings.TrimPrefix(srv.URL, "http://"))
	tellOwner.Store(true)
	t.Cleanup(func() { tellOwner.Store(false) })

	if !ToldOwner(time.Second) {
		t.Fatal("nothing on its way, ToldOwner didn't end at once")
	}
	relayTold("renewed", "plugin:x", "held@example.com")
	if ToldOwner(20 * time.Millisecond) {
		t.Fatal("a relay held by the owner, ToldOwner said every relay ended")
	}
	close(hold)
	if !ToldOwner(10 * time.Second) {
		t.Fatal("the held relay let go, never told in 10s")
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			relayTold("renewed", "plugin:x", fmt.Sprintf("u%d@example.com", i))
		}
	}()
	waited := true
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			waited = ToldOwner(10*time.Second) && waited
		}
	}()
	wg.Wait()
	if !waited || !ToldOwner(10*time.Second) {
		t.Fatal("relays starting beside it, ToldOwner never saw them end in 10s")
	}
}
