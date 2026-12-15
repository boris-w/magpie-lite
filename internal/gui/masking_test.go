package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

// Try it under Settings › Privacy shows what a request would send: with
// Keep a key's form on, a made-up key of the same form, not a
// placeholder.
func TestMaskingPreviewKeepsKeyForm(t *testing.T) {
	const key = "sk_w3axCByTQgK1PxqPhfKTrJOLBqz6sbZv"
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	srv := webPageHandler(t, webHost{func() {}}, nil)
	preview := func() string {
		rw := httptest.NewRecorder()
		srv.ServeHTTP(rw, httptest.NewRequest("POST", "/api/masking/preview", strings.NewReader(`{"text":"用密钥 `+key+` 部署可以吗，或用密钥 OPENAI_API_KEY=`+key+`"}`)))
		var out struct{ Text string }
		if err := json.Unmarshal(rw.Body.Bytes(), &out); err != nil {
			t.Fatalf("%v %s", err, rw.Body)
		}
		return out.Text
	}
	for _, shape := range []bool{false, true} {
		if err := settings.Save(settings.Settings{Redact: true, RedactShape: shape}); err != nil {
			t.Fatal(err)
		}
		got := preview()
		if strings.Contains(got, key) || strings.Contains(got, "{{") == shape || shape && (!strings.Contains(got, "=sk_") || !strings.Contains(got, "用密钥 sk_")) {
			t.Errorf("keep form %v: %q", shape, got)
		}
	}
}

// Export › Save as a file (JenrySun on X) writes the saved Masked words
// or Never mask a word a line, as Import… reads them back, and never over
// an earlier file. An unreadable settings file or an unknown list writes
// nothing.
func TestMaskWordsSavedAsFile(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	words, allow := []string{"Project Falcon", "build-01", "张三"}, []string{"ops@company.com"}
	if err := settings.Save(settings.Settings{Redact: true, RedactWords: words, RedactAllow: allow}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	p, n, err := saveMaskWords("words", dir)
	if err != nil || n != 3 || filepath.Base(p) != "magpie-masked-words.txt" {
		t.Fatalf("words: %q %d %v", p, n, err)
	}
	if got := read(p); got != "Project Falcon\nbuild-01\n张三\n" {
		t.Fatalf("words file %q", got)
	}
	again, _, err := saveMaskWords("words", dir)
	if err != nil || filepath.Base(again) != "magpie-masked-words-2.txt" || read(p) != "Project Falcon\nbuild-01\n张三\n" {
		t.Fatalf("again: %q %v, first now %q", again, err, read(p))
	}
	p, n, err = saveMaskWords("allow", dir)
	if err != nil || n != 1 || filepath.Base(p) != "magpie-never-mask.txt" || read(p) != "ops@company.com\n" {
		t.Fatalf("allow: %q %d %v", p, n, err)
	}
	before, _ := os.ReadDir(dir)
	if _, _, err := saveMaskWords("rules", dir); err == nil {
		t.Fatal("an unknown list was saved")
	}
	if err := os.WriteFile(settings.Path(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := saveMaskWords("words", dir); err == nil {
		t.Fatal("an unreadable settings file was saved as a list")
	}
	if after, _ := os.ReadDir(dir); len(after) != len(before) {
		t.Fatalf("files %d, then %d", len(before), len(after))
	}
	// the route says the file and how many, and refuses a GET
	srv := webPageHandler(t, webHost{func() {}}, nil)
	rw := httptest.NewRecorder()
	srv.ServeHTTP(rw, httptest.NewRequest("GET", "/api/masking/words/export", nil))
	if rw.Code == http.StatusOK {
		t.Fatalf("GET export: %d", rw.Code)
	}
	rw = httptest.NewRecorder()
	srv.ServeHTTP(rw, httptest.NewRequest("POST", "/api/masking/words/export", strings.NewReader(`{"list":"nope"}`)))
	if rw.Code == http.StatusOK {
		t.Fatalf("POST an unknown list: %d %s", rw.Code, rw.Body)
	}
	// and with a readable list, writes it to Downloads and says where
	if err := os.Remove(settings.Path()); err != nil {
		t.Fatal(err)
	}
	if err := settings.Save(settings.Settings{Redact: true, RedactWords: words, RedactAllow: allow}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(h, "Downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if d := downloads(); !strings.HasPrefix(d, h) {
		t.Fatalf("Downloads is %s, outside the test's HOME", d)
	}
	rw = httptest.NewRecorder()
	srv.ServeHTTP(rw, httptest.NewRequest("POST", "/api/masking/words/export", strings.NewReader(`{"list":"allow"}`)))
	var got struct {
		Path string `json:"path"`
		N    int    `json:"n"`
	}
	if rw.Code != http.StatusOK || json.Unmarshal(rw.Body.Bytes(), &got) != nil || got.N != 1 || filepath.Base(got.Path) != "magpie-never-mask.txt" {
		t.Fatalf("POST allow: %d %s", rw.Code, rw.Body)
	}
	if read(filepath.Join(downloads(), "magpie-never-mask.txt")) != "ops@company.com\n" {
		t.Fatal("the route's file isn't the list")
	}
}
