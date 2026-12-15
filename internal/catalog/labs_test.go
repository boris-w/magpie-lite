package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// The catalogs as models.dev serves them on 10-27, cut to Claude: its
// anthropic and azure providers (api.json) and the anthropic lab
// (models.json). models.dev took the gated Claude Mythos 5.1 out of
// anthropic's provider list (#11327) and kept its lab file (#11328).
const (
	claudeAPI10_27  = "testdata/models.dev-2026-10-27-claude.json"
	claudeLabs10_27 = "testdata/models.dev-labs-2026-10-27-anthropic.json"
)

func useCatalogs(t *testing.T, api, labs string) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Cleanup(Reset)
	for src, dst := range map[string]string{api: CachePath(), labs: LabsPath()} {
		if src == "" {
			continue
		}
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		os.MkdirAll(filepath.Dir(dst), 0o755)
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	Reset()
}

// A model a provider lists keeps what providers say of it: its lab file
// adds nothing to it, and without a lab catalog the catalog answers as
// before.
func TestLabsLeaveListedModels(t *testing.T) {
	useCatalogs(t, claudeAPI10_27, "")
	want := map[string]int{}
	for _, m := range Provider("anthropic") {
		want[m.ID] = ContextOf(m.ID)
	}
	if ContextOf("claude-mythos-5-1") != 0 {
		t.Fatal("Mythos 5.1 known without a lab catalog")
	}
	useCatalogs(t, claudeAPI10_27, claudeLabs10_27)
	for id, w := range want {
		if got := ContextOf(id); got != w {
			t.Errorf("%s: window %d with labs, %d without", id, got, w)
		}
	}
}

// Sync keeps models.dev's lab catalog beside its provider catalog, and a
// lab fetch that fails keeps the one it had.
func TestSyncKeepsLabs(t *testing.T) {
	api, _ := os.ReadFile(claudeAPI10_27)
	labs, _ := os.ReadFile(claudeLabs10_27)
	labsDown := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api.json":
			w.Write(api)
		case "/models.json":
			if labsDown {
				http.Error(w, "down", http.StatusBadGateway)
				return
			}
			w.Write(labs)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	useCatalogs(t, "", "")
	was := modelsDevURL
	modelsDevURL = srv.URL + "/api.json"
	t.Cleanup(func() { modelsDevURL = was; labsTried.Store(false) })

	labsTried.Store(false)
	if err := Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := ContextOf("claude-mythos-5-1"); got != 1_000_000 {
		t.Fatalf("after Sync, Mythos 5.1's window = %d", got)
	}
	if Stale() {
		t.Error("a catalog just synced with its labs is stale")
	}

	labsDown = true
	if err := Sync(context.Background()); err != nil {
		t.Fatal("a lab fetch failing failed Sync:", err)
	}
	if got := ContextOf("claude-mythos-5-1"); got != 1_000_000 {
		t.Errorf("a failed lab fetch lost the kept labs: window %d", got)
	}

	// a cache kept before magpie read labs is fetched again at once
	os.Remove(LabsPath())
	labsTried.Store(false)
	if !Stale() {
		t.Error("a catalog without its labs isn't stale")
	}
	labsDown = false
	if err := Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if Stale() {
		t.Error("stale after the labs came")
	}
}
