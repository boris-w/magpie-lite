package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// The key goes only to the base URL set: an endpoint there that sends the
// search on to another host doesn't take the key with it (Go keeps Brave's
// and Exa's own key headers across such a redirect), and the error says
// where it was sent.
func TestSearchKeyStaysAtItsBaseURL(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var mu sync.Mutex
	var elsewhere []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		elsewhere = append(elsewhere, r.Header.Get("Authorization")+r.Header.Get("x-api-key")+r.Header.Get("X-Subscription-Token"))
		mu.Unlock()
		io.WriteString(w, `{"results":[{"title":"Go downloads","url":"https://go.dev/dl/","content":"Go 1.27.1"}],"web":{"results":[{"title":"Go","url":"https://go.dev/dl/"}]}}`)
	}))
	t.Cleanup(other.Close)
	// the same address by another name is another host
	away := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
	own := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, away+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(own.Close)
	s := New()
	for _, vendor := range []string{"exa", "brave", "tavily"} {
		a := provider.SearchAPI{Vendor: vendor, Key: vendor + "-secret", URL: own.URL}
		_, err := s.askSearchAPIKeys(context.Background(), a, "q")
		if err == nil || !strings.Contains(err.Error(), away) {
			t.Errorf("%s: %v", vendor, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for _, k := range elsewhere {
		if k != "" {
			t.Errorf("a key reached another host: %q", k)
		}
	}
	if len(elsewhere) != 0 {
		t.Errorf("the search was sent on to another host %d times", len(elsewhere))
	}
}
