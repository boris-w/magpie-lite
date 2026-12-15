//go:build gatewayonly

package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

func TestGatewayOnlyRoutes(t *testing.T) {
	fresh(t)
	s := New()
	h := s.routes()
	for _, path := range []string{"/v1/models", "/v1/chat/completions", "/v1/responses", "/v1/messages", "/v1beta/models", "/v1/embeddings"} {
		method := "POST"
		if strings.HasSuffix(path, "/models") {
			method = "GET"
		}
		if _, route := h.Handler(httptest.NewRequest(method, path, nil)); route == "/" || route == "" {
			t.Errorf("%s %s does not reach a gateway handler", method, path)
		}
	}
	for _, path := range []string{ChatPagePath, ClaudeRunsPath, CodexPath + "/models", ArtifactPagePath + "demo", MemoryMCPPath, SessionsMCPPath, claudeMCPPath + "demo", GoroutinesPath} {
		for _, method := range []string{"GET", "POST"} {
			if _, route := h.Handler(httptest.NewRequest(method, path, nil)); route != "/" {
				t.Errorf("%s %s still reaches %q", method, path, route)
			}
		}
	}
}

// Even if a request held a route from a machine with a client subscription,
// Lite must refuse it before entering the client bridge.
func TestGatewayOnlyStaleSubscription(t *testing.T) {
	fresh(t)
	req := httptest.NewRequest("POST", "/v1/messages", nil)
	p := provider.Provider{ID: "claude", Account: &provider.Account{Agent: "claude"}}
	w := httptest.NewRecorder()
	status, msg := New().attempt(w, req, provider.Anthropic, p, "demo", []byte(`{"model":"demo","messages":[]}`), &Call{})
	if status != http.StatusBadGateway || !strings.Contains(msg, "Magpie Lite") {
		t.Fatalf("subscription returned %d %q", status, msg)
	}
}
