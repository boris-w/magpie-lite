package provider

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/agentenv"
	"github.com/yetone/magpie/internal/settings"
)

// oneOpenCodeGo saves one OpenCode Go key, whose plan's window the vendor
// (a fake) answers, and says how many times it was asked.
func oneOpenCodeGo(t *testing.T) *atomic.Int32 {
	t.Helper()
	isolate(t)
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(h, ".local", "share"))
	t.Setenv("PATH", h)
	for _, v := range agentenv.Vars {
		t.Setenv(v, "")
	}
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Host")+r.URL.Path == "opencode.ai/zen/go/v1/usage" {
			asked.Add(1)
			w.Write([]byte(`{"usage":{"rolling":{"percent":5,"resetsAt":"2099-09-25T20:00:00Z"}}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	old := http.DefaultClient.Transport
	http.DefaultClient.Transport = rewrite{srv}
	t.Cleanup(func() { http.DefaultClient.Transport = old })
	if err := Save(Provider{ID: "go", Name: "OpenCode Go", Chat: "https://opencode.ai/zen/go/v1", Key: "go-k"}); err != nil {
		t.Fatal(err)
	}
	was := quotasReadAt.Load()
	quotasReadAt.Store(0)
	t.Cleanup(func() { quotasReadAt.Store(was); forgetPlanQuotas() })
	return &asked
}

func setQuotaEvery(t *testing.T, every int, reads string) {
	t.Helper()
	s := settings.Load()
	s.QuotaEvery, s.QuotaReads = every, reads
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
}

// The background refresh is off unless set, refused at a value Settings
// doesn't offer, and off while allowances are read only when asked (#1518),
// which would hold every read it made.
func TestQuotaEvery(t *testing.T) {
	oneOpenCodeGo(t)
	t.Cleanup(func() { setQuotaEvery(t, 0, "") })
	if d := QuotaEvery(); d != 0 {
		t.Fatalf("by default the background refresh is every %v, want off", d)
	}
	setQuotaEvery(t, 15, "")
	if d := QuotaEvery(); d != 15*time.Minute {
		t.Fatalf("set to 15, the background refresh is every %v", d)
	}
	setQuotaEvery(t, 15, "asked")
	if d := QuotaEvery(); d != 0 {
		t.Fatalf("read only when asked, the background refresh is every %v, want off", d)
	}
	s := settings.Load()
	s.QuotaEvery, s.QuotaReads = 7, ""
	if err := settings.Save(s); err == nil {
		t.Fatal("a background refresh every 7 minutes, which Settings doesn't offer, was saved")
	}
}
