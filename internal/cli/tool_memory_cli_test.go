package cli

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/gateway"
)

// toolSandbox is a HOME of the test's own and a real gateway in front of
// it, which magpie tool asks. It is what the gateway sent back, every
// answer and event stream, for a test to read.
func toolSandbox(t *testing.T) *sentBack {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("MAGPIE_PUBLIC_URL", "")
	sent := &sentBack{}
	h := gateway.New().Handler()
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(&teeWriter{w, sent}, r)
	}))
	t.Cleanup(gw.Close)
	t.Setenv("MAGPIE_GATEWAY", gw.URL)
	return sent
}

// sentBack is every byte the gateway wrote back, from all its handlers.
type sentBack struct {
	mu sync.Mutex
	b  []byte
}

func (s *sentBack) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.b)
}

// teeWriter copies what a handler writes into sent, and flushes as the
// writer it wraps does, so an event stream still goes out event by event.
type teeWriter struct {
	http.ResponseWriter
	sent *sentBack
}

func (w *teeWriter) Write(b []byte) (int, error) {
	w.sent.mu.Lock()
	w.sent.b = append(w.sent.b, b...)
	w.sent.mu.Unlock()
	return w.ResponseWriter.Write(b)
}

func (w *teeWriter) Flush() { http.NewResponseController(w.ResponseWriter).Flush() }

func (w *teeWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
