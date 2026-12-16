package gui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientConnectionsAreLocalOnly(t *testing.T) {
	sandboxHome(t)
	// Exercise the same route registration and middleware as the page.
	// A test registering its own copy would pass with the route missing.
	mux := webPageHandler(t, webHost{}, nil)
	const list = `{"action":"list","client":"claude"}`
	for _, tc := range []struct {
		peer, forwarded, body string
		code                  int
	}{
		{"192.0.2.4:80", "", list, 403},
		{"127.0.0.1:80", "192.0.2.1", list, 403},
		{"127.0.0.1:80", "", list, 200},
		{"[::1]:80", "", `{"action":"list","client":"codex"}`, 200},
		{"127.0.0.1:80", "", `{"action":"list","client":"claude","path":"other"}`, 400},
		{"127.0.0.1:80", "", `{"action":"preview","client":"codex","key":"arbitrary"}`, 400},
		{"127.0.0.1:80", "", list + list, 400},
		{"127.0.0.1:80", "", `{"action":"apply","client":"claude","mode":"restore"}`, 400},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/client-connection", strings.NewReader(tc.body))
		req.RemoteAddr = tc.peer
		if tc.forwarded != "" {
			req.Header.Set("X-Forwarded-For", tc.forwarded)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != tc.code || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("at %s, expected %d, got %d (%s)", tc.peer, tc.code, w.Code, w.Body.String())
		}
	}
}
