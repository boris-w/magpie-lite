package gateway

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// A request magpie put on another model that it can't serve names that
// model in its 404, not the one the client asked for: #6719's "magpie
// knows no model X; did you mean X?" named a model magpie serves.
func TestClaudeDesktopMovedUnknownNamesTarget(t *testing.T) {
	claude := &fake{t: t, reply: deepseekReply}
	up := setup(t, provider.Anthropic, claude)
	if err := provider.Save(provider.Provider{ID: "leee", Name: "leee", Key: "k", Anthropic: up.URL, Models: []string{"claude-haiku-5-5"}}); err != nil {
		t.Fatal(err)
	}
	// the opus tier picked on a group since deleted
	if err := os.MkdirAll(filepath.Dir(desktopTiersPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desktopTiersPath(), []byte(`{"opus":"group/gone"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := New()
	req := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(`{"model":"claude-opus-5-5","max_tokens":1000,"tools":[{"name":"Bash","input_schema":{"type":"object"}}],"messages":[{"role":"user","content":"hi"}]}`))
	req.Header.Set("x-api-key", Token+"-claude-desktop")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh) Claude/2.7032.0 Chrome/140.0 Electron/38.0")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `magpie knows no model \"group/gone\"`) || !strings.Contains(body, `claude-opus-5-5`) {
		t.Fatalf("the 404 doesn't name the model it was put on and the one asked for: %s", body)
	}
	if claude.got != nil {
		t.Fatalf("sent on: %s", claude.got)
	}
}
