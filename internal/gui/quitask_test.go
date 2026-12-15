package gui

import (
	"net/http/httptest"
	"testing"
	"time"
)

// A Quit the user chose while agents go through magpie asks first
// (Aisiverto on X: Codex's 502s after magpie was quit, with nothing to
// say why). The window's Quit reaches AskQuit; the question's own Quit
// (now=1) quits; a browser's page (magpie web) has no window to ask in
// and quits.
func TestWindowQuitAsksFirst(t *testing.T) {
	quits := 0
	asked := make(chan struct{}, 4)
	h := webPageHandler(t, askingHost{webHost{quit: func() { quits++ }}, asked}, nil)
	post := func(url string) {
		t.Helper()
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest("POST", url, nil))
		if r.Code != 204 {
			t.Fatalf("%s: %d %s", url, r.Code, r.Body)
		}
	}

	post("/api/window/quit")
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("the window's Quit didn't ask (AskQuit never ran)")
	}
	if quits != 0 {
		t.Fatalf("the window's Quit quit %d times without asking", quits)
	}

	post("/api/window/quit?now=1")
	if quits != 1 {
		t.Fatalf("the question's Quit (now=1) quit %d times, want 1", quits)
	}
	select {
	case <-asked:
		t.Fatal("the question's own Quit asked again")
	default:
	}

	web := webPageHandler(t, webHost{quit: func() { quits++ }}, nil)
	r := httptest.NewRecorder()
	web.ServeHTTP(r, httptest.NewRequest("POST", "/api/window/quit", nil))
	if quits != 2 {
		t.Fatalf("a browser's Quit quit %d times, want at once", quits-1)
	}
}

// askingHost is a host that asks, as the app's does.
type askingHost struct {
	webHost
	asked chan struct{}
}

func (h askingHost) AskQuit() { h.asked <- struct{}{} }

// With agents connected the first Quit asks; a second within a minute of
// the question quits (the user was told, and it is the way out should the
// window not show the question); later, it asks again.
func TestQuitNow(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	asked := now.Add(-10 * time.Second).UnixNano()
	for _, c := range []struct {
		name  string
		asked int64
		wired int
		want  bool
	}{
		{"nothing connected", 0, 0, true},
		{"nothing connected, asked before", asked, 0, true},
		{"connected, never asked", 0, 2, false},
		{"connected, asked 10s ago", asked, 1, true},
		{"connected, asked 2m ago", now.Add(-2 * time.Minute).UnixNano(), 1, false},
	} {
		if got := quitNow(c.asked, now, c.wired); got != c.want {
			t.Errorf("%s: quitNow = %v, want %v", c.name, got, c.want)
		}
	}
}
