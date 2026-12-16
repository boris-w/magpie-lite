package clientconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/testenv"
)

func TestMain(m *testing.M) {
	testenv.NoTestLog()
	os.Exit(testenv.RunIn(m, func(string) { testenv.Offline() }))
}

const (
	alpha = "sk-synthetic-first-fixture"
	beta  = "sk-synthetic-second-fixture"
	off   = "sk-disabled-fixture"
)

func example(t *testing.T, client string) Selection {
	t.Helper()
	testenv.SetHome(t, t.TempDir())
	for _, k := range []string{"XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(k, t.TempDir())
	}
	for _, k := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(k, "")
	}
	t.Setenv("MAGPIE_ADDR", "127.0.0.1:17290")
	p := provider.Provider{
		ID: "demo", Name: "Demo", Models: []string{"demo-model", "other-model"}, ListOff: true,
		Responses: "https://open.example.invalid/v1/responses", Anthropic: "https://api.example.invalid/anthropic/v1/messages",
		Key: alpha, KeyName: "Work", Keys: []provider.KeyAccount{{Key: beta, Name: "Two"}, {Key: off, Off: true}},
	}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	return Selection{Client: client, Mode: direct, Model: "demo/demo-model", KeyID: provider.KeyID(beta)}
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("unexpected file %s (%v)", path, err)
	}
}

func private(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Errorf("mode %s for %s", info.Mode(), path)
	}
}

func plan(t *testing.T, s Selection) Preview {
	t.Helper()
	p, err := Plan(s)
	if err != nil || p.Revision == "" {
		t.Fatalf("%s %s preview: %v", s.Client, s.Mode, err)
	}
	return p
}

func apply(t *testing.T, s Selection) Preview {
	t.Helper()
	p := plan(t, s)
	if err := Apply(s, p.Revision); err != nil {
		t.Fatalf("%s %s apply: %v", s.Client, s.Mode, err)
	}
	return p
}

func TestFreshConnections(t *testing.T) {
	for _, client := range []string{claude, codex} {
		t.Run(client, func(t *testing.T) {
			s := example(t, client)
			c, err := List(client)
			if err != nil || c.Current != nil || len(c.Keys["demo"]) != 2 {
				t.Fatalf("list: %v (%d keys)", err, len(c.Keys["demo"]))
			}
			p := plan(t, s)
			_, state, err := paths(client)
			if err != nil {
				t.Fatal(err)
			}
			if p.File != c.File || !p.Create || p.Model != "demo-model" {
				t.Fatalf("unexpected preview: %+v", p)
			}
			b, _ := json.Marshal([]any{c, p})
			for _, k := range []string{alpha, beta, off} {
				if bytes.Contains(b, []byte(k)) {
					t.Fatal("exposed key in choices or preview")
				}
			}
			absent(t, filepath.Dir(p.File))
			absent(t, state)
			absent(t, state+".lock")
			if err := Apply(s, ""); !errors.Is(err, errStale) {
				t.Fatalf("missing revision: %v", err)
			}
			if err := Apply(s, p.Revision); err != nil {
				t.Fatal(err)
			}
			private(t, p.File)
			private(t, state)
			if strings.Contains(read(t, state), beta) {
				t.Fatal("copied provider credential to undo record")
			}
			c, err = List(client)
			if err != nil || c.Current == nil || *c.Current != s || c.Changed {
				t.Fatalf("connection not remembered: %v", err)
			}
			if err := Apply(s, p.Revision); !errors.Is(err, errStale) {
				t.Fatalf("accepted an old preview: %v", err)
			}
			apply(t, Selection{Client: client, Mode: restore})
			absent(t, p.File)
			absent(t, state)
		})
	}
}

func TestRestoreKeepsLaterContentInNewFiles(t *testing.T) {
	for _, client := range []string{claude, codex} {
		t.Run(client, func(t *testing.T) {
			s := example(t, client)
			path := apply(t, s).File
			if client == claude {
				if err := edit.SetJSON(path, edit.KV{Path: "env.LATER", Value: "keep-me"}); err != nil {
					t.Fatal(err)
				}
			} else {
				write(t, path, read(t, path)+"\n[mcp_servers.work]\ncommand = 'keep-me'\n")
			}
			apply(t, Selection{Client: client, Mode: restore})
			now := read(t, path)
			if !strings.Contains(now, "keep-me") || strings.Contains(now, beta) || strings.Contains(now, "demo-model") {
				t.Fatal("undo did not isolate later client edits")
			}
		})
	}
}

func TestClaudeSwitchThenRestore(t *testing.T) {
	s := example(t, claude)
	path, state, err := paths(claude)
	if err != nil {
		t.Fatal(err)
	}
	orig := "\ufeff{\r\n  // preserve user settings\r\n  \"env\": {\"OTHER\":\"user-value\",\"ANTHROPIC_API_KEY\":\"old-credential\"},\r\n  \"permissions\":{\"allow\":[]}\r\n}\r\n"
	write(t, path, orig)
	login := filepath.Join(filepath.Dir(path), ".credentials.json")
	write(t, login, "untouched")
	p := apply(t, s)
	if p.Base != "https://api.example.invalid/anthropic" || p.Create {
		t.Fatalf("bad address: %s", p.Base)
	}
	now := read(t, path)
	if !strings.Contains(now, beta) || strings.Contains(now, alpha) || strings.Contains(now, "old-credential") ||
		!strings.Contains(now, "ANTHROPIC_MODEL") {
		t.Fatal("wrong key or model")
	}
	if strings.Contains(read(t, state), "user-value") {
		t.Fatal("copied an unrelated setting")
	}
	if err := edit.SetJSON(path, edit.KV{Path: "env.EXTRA", Value: "later"}); err != nil {
		t.Fatal(err)
	}
	v := Selection{Client: claude, Mode: viaGateway, Model: s.Model}
	p = apply(t, v)
	now = read(t, path)
	if p.Base != gateway.URL() || p.Model != s.Model || strings.Contains(now, beta) || !strings.Contains(now, "ANTHROPIC_AUTH_TOKEN") {
		t.Fatal("gateway connection did not replace direct")
	}
	apply(t, Selection{Client: claude, Mode: restore})
	now = read(t, path)
	for _, want := range []string{"\ufeff{", "\r\n", "// preserve user settings", "permissions", "old-credential", "user-value", "later"} {
		if !strings.Contains(now, want) {
			t.Errorf("missing %q after restore", want)
		}
	}
	if strings.Contains(now, "ANTHROPIC_MODEL") || strings.Contains(now, "ANTHROPIC_AUTH_TOKEN") || read(t, login) != "untouched" {
		t.Fatal("incomplete restore")
	}
	absent(t, state)
}

func TestCodexSwitchThenRestore(t *testing.T) {
	s := example(t, codex)
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	path, state, err := paths(codex)
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || path != filepath.Join(real, "config.toml") {
		t.Fatal("CODEX_HOME was ignored")
	}
	orig := "# user config\r\nmodel = 'old-model' # keep this\r\nmodel_provider = \"old\"\r\n[model_providers.old]\r\nname = \"Old\"\r\n[mcp_servers.notes]\r\ncommand = 'notes'\r\n"
	write(t, path, orig)
	login := filepath.Join(dir, "auth.json")
	write(t, login, "untouched")
	p := apply(t, s)
	now := read(t, path)
	if p.Base != "https://open.example.invalid/v1" || !strings.Contains(now, beta) || strings.Contains(now, alpha) ||
		!strings.Contains(now, `wire_api = "responses"`) || !strings.Contains(now, `model = "demo-model"`) {
		t.Fatal("wrong Codex provider")
	}
	if strings.Contains(read(t, state), "mcp_servers") {
		t.Fatal("copied unrelated Codex settings")
	}
	write(t, path, now+"\r\n[mcp_servers.later]\r\ncommand = 'later'\r\n")
	p = apply(t, Selection{Client: codex, Mode: viaGateway, Model: s.Model})
	if p.Base != gateway.URL()+"/v1" || p.Model != s.Model || strings.Contains(read(t, path), beta) {
		t.Fatal("wrong gateway address or model")
	}
	apply(t, Selection{Client: codex, Mode: restore})
	now = read(t, path)
	for _, want := range []string{"# user config", "\r\n", "# keep this", "old-model", `model_provider = "old"`, "[model_providers.old]", "[mcp_servers.notes]", "[mcp_servers.later]", "command = 'later'"} {
		if !strings.Contains(now, want) {
			t.Errorf("missing %q after restore", want)
		}
	}
	if strings.Contains(now, providerID) || read(t, login) != "untouched" {
		t.Fatal("incomplete restore")
	}
	absent(t, state)
}
