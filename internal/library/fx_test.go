package library

import (
	"encoding/json"
	"strings"
	"testing"
)

// What fx refuses in its own mcp.json isn't given to it: an Authorization
// header (a project's .mcp.json alone may have one), a header fx sets
// itself, and plain http to another machine. The hub's entry on this
// computer's gateway has none of these, and is given a startup timeout
// in fx's milliseconds, past the hub's tools/list wait.
func TestFxMCPRefuses(t *testing.T) {
	f := &mcpFile{Format: fmtFx}
	for _, c := range []struct {
		s    Server
		want error
	}{
		{Server{Transport: "http", URL: "https://x/mcp", Headers: map[string]string{"authorization": "Bearer t"}}, errFxAuth},
		{Server{Transport: "http", URL: "https://x/mcp", Headers: map[string]string{"Content-Type": "text/plain"}}, errFxHead},
		{Server{Transport: "http", URL: "https://x/mcp", Headers: map[string]string{"Mcp-Param-Foo": "1"}}, errFxHead},
		{Server{Transport: "http", URL: "http://192.168.1.2:3425/mcp"}, errFxURL},
		{Server{Transport: "sse", URL: "https://u:p@x/sse"}, errFxURL},
		{Server{Transport: "http", URL: "https://x/mcp#a"}, errFxURL},
		{Server{Transport: "http", URL: "http://localhost:3425/mcp", Headers: map[string]string{"X-Api-Key": "k"}}, nil},
		{Server{Transport: "sse", URL: "http://[::1]:9/sse"}, nil},
		{Server{Transport: "stdio", Command: "npx", Env: map[string]string{"Authorization": "x"}}, nil},
	} {
		if err := f.supports(&c.s); err != c.want {
			t.Errorf("%+v: %v, want %v", c.s, err, c.want)
		}
	}
	hub := &Server{Name: HubEntry, Transport: "http", URL: "http://127.0.0.1:3425/mcp/hub/fx", StartupTimeout: hubEntryStart()}
	if err := f.supports(hub); err != nil {
		t.Fatalf("the hub's entry: %v", err)
	}
	b, _ := json.Marshal(f.encode(hub))
	if want := `"startup_timeout_ms":` + jsonNum(hubEntryStart()*1000); !strings.Contains(string(b), want) {
		t.Errorf("the hub's entry %s, want %s", b, want)
	}
}

func jsonNum(n int) string { b, _ := json.Marshal(n); return string(b) }

// An entry is read back as fx reads it (parseServerEntry): no type, local
// or stdio is a command, whole or an array with its args, environment over
// env; http and streamable-http are one; a url with no type, or a type fx
// doesn't know, is no server.
func TestFxMCPReadBack(t *testing.T) {
	f := &mcpFile{Format: fmtFx}
	for _, c := range []struct {
		entry string
		want  *Server
	}{
		{`{"command": "uvx", "args": ["a"], "env": {"K": "V"}}`, &Server{Transport: "stdio", Command: "uvx", Args: []string{"a"}, Env: map[string]string{"K": "V"}}},
		{`{"type": "local", "command": ["uvx", "a"], "args": ["ignored"], "environment": {"K": "E"}, "env": {"K": "V"}}`, &Server{Transport: "stdio", Command: "uvx", Args: []string{"a"}, Env: map[string]string{"K": "E"}}},
		{`{"type": "stdio", "command": "uvx"}`, &Server{Transport: "stdio", Command: "uvx"}},
		{`{"type": "http", "url": "https://x/mcp", "headers": {"A": "b"}}`, &Server{Transport: "http", URL: "https://x/mcp", Headers: map[string]string{"A": "b"}}},
		{`{"type": "streamable-http", "url": "https://x/mcp"}`, &Server{Transport: "http", URL: "https://x/mcp"}},
		{`{"type": "sse", "url": "https://x/sse"}`, &Server{Transport: "sse", URL: "https://x/sse"}},
		{`{"url": "https://x/mcp"}`, nil},
		{`{"type": "remote", "url": "https://x/mcp"}`, nil},
		{`{"type": "", "command": "uvx"}`, nil},
		{`{"type": 1, "command": "uvx"}`, nil},
		{`{"command": ["uvx", 1]}`, nil},
		{`{"command": []}`, nil},
	} {
		var m map[string]any
		if err := json.Unmarshal([]byte(c.entry), &m); err != nil {
			t.Fatal(err)
		}
		s, ok := f.decode("x", m)
		if c.want == nil {
			if ok {
				t.Errorf("%s read as %+v", c.entry, s)
			}
			continue
		}
		c.want.Name = "x"
		if !ok || !s.same(c.want) {
			t.Errorf("%s read as %+v, want %+v", c.entry, s, c.want)
		}
	}
}
