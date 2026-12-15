package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/mcpauth/mcpauthtest"
)

// The same holds for a signed-in MCP server magpie proxies: a body cut at
// 32 MiB went to the server, with the user's sign-in, as a shorter message.
func TestMCPProxyRejectsOversizedBody(t *testing.T) {
	fresh(t)
	f := mcpauthtest.New(t)
	f.SignIn(t, "neon")
	gw := httptest.NewServer(New().Handler())
	defer gw.Close()
	const limit = 32 << 20
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call"}`
	bounded := call + strings.Repeat(" ", limit-len(call))
	post := func(body string) int {
		t.Helper()
		// no Content-Length: the body goes chunked
		req, _ := http.NewRequest("POST", gw.URL+"/mcp/neon", struct{ *strings.Reader }{strings.NewReader(body)})
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+Token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post(bounded); code != http.StatusOK {
		t.Fatalf("a body exactly at the limit must go through: %d", code)
	}
	n := len(f.Calls)
	if code := post(bounded + " "); code != http.StatusRequestEntityTooLarge {
		t.Errorf("a body one byte past the limit: got HTTP %d, want 413", code)
	}
	if len(f.Calls) != n {
		t.Errorf("an oversized body reached the server: %q", f.Calls[n:])
	}
}
