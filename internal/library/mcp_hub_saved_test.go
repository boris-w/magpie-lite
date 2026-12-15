package library

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/gateway"
)

// wlz6, #7485: a sync may be waiting on a WSL skill directory while it
// holds mu, but the gateway and router can use the last saved Library
func TestHubReadsSavedLibraryWhileSyncLocked(t *testing.T) {
	hubSandbox(t)
	library := Library{
		MCPHub: true,
		MCP: []*Server{
			{Name: "web", Transport: "http", URL: "https://example.invalid/mcp", Agents: []string{"codex"}},
		},
	}
	if err := library.save(); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		name string
		read func() error
	}{
		{"gateway status", func() error {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.RemoteAddr, request.Host = "127.0.0.1:50000", "127.0.0.1:3425"
			response := httptest.NewRecorder()
			gateway.New().Front().ServeHTTP(response, request)
			var info struct {
				MCPHub bool `json:"mcp_hub"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
				return err
			}
			if response.Code != http.StatusOK || !info.MCPHub {
				return fmt.Errorf("gateway status = %d: %s", response.Code, response.Body)
			}
			return nil
		}},
		{"router calls", func() error {
			servers := hubServers("codex")
			if len(servers) != 1 || servers[0].Name != "web" {
				return fmt.Errorf("router servers = %+v", servers)
			}
			return nil
		}},
		{"router descriptions", func() error {
			servers := (theHub{}).Servers("codex")
			if len(servers) != 1 || servers[0].Name != "web" {
				return fmt.Errorf("router descriptions = %+v", servers)
			}
			return nil
		}},
	} {
		t.Run(check.name, func(t *testing.T) {
			mu.Lock()
			done := make(chan error, 1)
			go func() { done <- check.read() }()
			select {
			case err := <-done:
				mu.Unlock()
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				mu.Unlock()
				<-done
				t.Fatal("waited for the Library sync to release its lock")
			}
		})
	}
}

func TestHubSavedReadsRefuseInvalidLibrary(t *testing.T) {
	hubSandbox(t)
	write(t, path(), `{"mcpHub":true`)
	if (theHub{}).On() {
		t.Fatal("router is on with an unreadable Library")
	}
	if servers := hubServers("codex"); len(servers) != 0 {
		t.Fatalf("router serves an unreadable Library: %+v", servers)
	}
	if servers := (theHub{}).Servers("codex"); len(servers) != 0 {
		t.Fatalf("router lists an unreadable Library: %+v", servers)
	}
}
