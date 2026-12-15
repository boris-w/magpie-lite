package gui

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

func TestStateSendsNoCredentials(t *testing.T) {
	sandboxHome(t)
	const pass, lan, gh = "hunter2-proxy-pass", "sk-magpie-statelanstatelanstatelan0123", "ghp_statetokenstatetoken0123"
	h := Handler(nil, nil)
	call := func(method, path, body string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code != 200 {
			t.Fatalf("%s %d %s", path, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	call("POST", "/api/proxies/save", `{"name":"Office","url":"http://10.0.0.1:8080","user":"me","pass":"`+pass+`"}`)
	s := settings.Load()
	if len(s.Proxies) != 1 || s.Proxies[0].Pass != pass {
		t.Fatalf("the proxy wasn't saved: %+v", s.Proxies)
	}
	s.LANKey, s.GitHubToken = lan, gh
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/state", "/api/state?last=1"} {
		body := call("GET", path, "")
		if path == "/api/state?last=1" && body == "null\n" {
			t.Fatal("no state was kept for the next start")
		}
		for _, secret := range []string{pass, lan, gh} {
			if strings.Contains(body, secret) {
				t.Errorf("%s carries %q", path, secret)
			}
		}
	}
	if s := settings.Load(); s.Proxies[0].Pass != pass || s.LANKey != lan || s.GitHubToken != gh {
		t.Fatal("the credentials on disk were changed")
	}
}
