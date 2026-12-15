package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLiteRoutes(t *testing.T) {
	fresh(t)
	s := New()
	h := s.routes()
	for _, path := range []string{"/v1/models", "/v1/chat/completions", "/v1/responses", "/v1/messages", "/v1beta/models", "/v1/embeddings", HubMCPPath + "cursor", HubMCPAll, SkillsArchivePath} {
		method := "POST"
		if strings.HasSuffix(path, "/models") || path == SkillsArchivePath {
			method = "GET"
		}
		if _, route := h.Handler(httptest.NewRequest(method, path, nil)); route == "/" || route == "" {
			t.Errorf("%s %s does not reach a gateway handler", method, path)
		}
	}
	for _, path := range []string{"/deepseek-chat", "/v1/magpie/claude-runs", "/backend-api/codex/models", "/a/demo", "/mcp/magpie/memory", "/mcp/magpie/sessions", "/_magpie/claude-mcp/demo", "/v1/magpie/goroutines"} {
		for _, method := range []string{"GET", "POST"} {
			if _, route := h.Handler(httptest.NewRequest(method, path, nil)); route != "/" {
				t.Errorf("%s %s still reaches %q", method, path, route)
			}
		}
	}
}
