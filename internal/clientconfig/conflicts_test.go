package clientconfig

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

func rejected(t *testing.T, s Selection, code string) {
	t.Helper()
	if _, err := Plan(s); err == nil || err.Error() != code {
		t.Fatalf("want %s, got %v", code, err)
	}
}

func TestManualChangesWin(t *testing.T) {
	for _, client := range []string{claude, codex} {
		t.Run(client, func(t *testing.T) {
			s := example(t, client)
			p := plan(t, s)
			added := "# my new config\n"
			if client == claude {
				added = `{"env":{"USER":"ok"}}`
			}
			write(t, p.File, added)
			if err := Apply(s, p.Revision); !errors.Is(err, errStale) || read(t, p.File) != added {
				t.Fatal("overwrote a new file")
			}
			p = plan(t, s)
			different := s
			different.KeyID = provider.KeyID(alpha)
			if err := Apply(different, p.Revision); !errors.Is(err, errStale) {
				t.Fatalf("key changed: %v", err)
			}
			prov, err := provider.Find("demo")
			if err != nil {
				t.Fatal(err)
			}
			prov.Responses, prov.Anthropic = "https://new.example.invalid/v1", "https://new.example.invalid"
			if err := provider.Save(*prov); err != nil {
				t.Fatal(err)
			}
			if err := Apply(s, p.Revision); !errors.Is(err, errStale) || read(t, p.File) != added {
				t.Fatalf("address changed: %v", err)
			}
			apply(t, s)
			changed := strings.Replace(read(t, p.File), "demo-model", "my-edit", 1)
			write(t, p.File, changed)
			c, err := List(client)
			if err != nil || !c.Changed {
				t.Fatal("missed an external change")
			}
			rejected(t, s, "changed")
			rejected(t, Selection{Client: client, Mode: restore}, "changed")
			if read(t, p.File) != changed {
				t.Fatal("manual edit lost")
			}
		})
	}
}

func TestRefuseConflictingOrBrokenConfig(t *testing.T) {
	for _, tc := range []struct{ client, contents, code string }{
		{claude, `{"env":{}, "env":{}}`, "format"},
		{claude, `{"env":{"ANTHROPIC_MODEL":null}}`, "format"},
		{claude, `{"env":[] }`, "format"},
		{claude, `{"env":{"CLAUDE_CODE_USE_BEDROCK":"1"}}`, "profile"},
		{codex, "model = [", "format"},
		{codex, "[model_providers.magpie_lite]\nname='mine'\n", "reserved"},
		{codex, "model_provider='magpie_lite'\n", "reserved"},
		{codex, "profile='work'\n[profiles.work]\nmodel='mine'\n", "profile"},
	} {
		t.Run(tc.client+"-"+tc.code, func(t *testing.T) {
			s := example(t, tc.client)
			path, state, err := paths(tc.client)
			if err != nil {
				t.Fatal(err)
			}
			write(t, path, tc.contents)
			rejected(t, s, tc.code)
			if read(t, path) != tc.contents {
				t.Fatal("changed a conflicting config")
			}
			absent(t, state)
		})
	}
}

func TestOnlyPermittedTargets(t *testing.T) {
	s := example(t, claude)
	for _, id := range []string{provider.KeyID(off), "", "wrong"} {
		copy := s
		copy.KeyID = id
		rejected(t, copy, "key")
	}
	rejected(t, Selection{Client: claude, Mode: viaGateway, Model: s.Model, KeyID: s.KeyID}, "invalid")
	rejected(t, Selection{Client: "../escape", Mode: direct, Model: s.Model}, "invalid")
	rejected(t, Selection{Client: claude, Mode: "other", Model: s.Model}, "invalid")
	rejected(t, Selection{Client: claude, Mode: direct, Model: "demo/unlisted", KeyID: s.KeyID}, "model")
	p := provider.Provider{ID: "chat", Name: "Chat", Chat: "https://chat.example.invalid/v1", Key: alpha, Models: []string{"chat-only"}, ListOff: true}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	s.KeyID, s.Model = provider.KeyID(alpha), "chat/chat-only"
	rejected(t, s, "protocol")
	s.Client = codex
	rejected(t, s, "protocol")
	s.Mode, s.KeyID = viaGateway, ""
	plan(t, s)
}

func TestNativeEndpointRequirements(t *testing.T) {
	s := example(t, claude)
	for _, base := range []string{"https://example.invalid?token=test", "https://user:pass@example.invalid", "http://example.invalid", "https://example.invalid#fragment"} {
		p := provider.Provider{ID: "demo", Name: "Demo", Anthropic: base, Key: beta}
		_, err := directTarget(s, provider.Entry{Provider: &p, ID: s.Model, Model: "demo-model"})
		if err == nil || err.Error() != "endpoint" {
			t.Fatalf("expected endpoint error, got %v", err)
		}
	}
}

func TestDirectCannotPointBackAtTheGateway(t *testing.T) {
	s := example(t, claude)
	for _, host := range []string{"localhost", "127.0.0.1", "[::1]"} {
		p := provider.Provider{ID: "demo", Name: "Demo", Anthropic: "http://" + host + ":" + gateway.Port(), Key: beta}
		_, err := directTarget(s, provider.Entry{Provider: &p, ID: s.Model, Model: "demo-model"})
		if err == nil || err.Error() != "gateway-required" {
			t.Fatalf("%s, expected gateway-required, got %v", host, err)
		}
	}
}

func TestRoutingGroupRequiresGateway(t *testing.T) {
	s := example(t, codex)
	if err := provider.SaveGroup(provider.Group{ID: "pair", Name: "Pair", Members: []string{s.Model, "demo/other-model"}}); err != nil {
		t.Fatal(err)
	}
	s.Model = "group/pair"
	rejected(t, s, "model")
	s.Mode, s.KeyID = viaGateway, ""
	if p := plan(t, s); p.Model != s.Model {
		t.Fatal("group name lost")
	}
}

func TestModelNamesAreResolvedForEachDestination(t *testing.T) {
	s := example(t, codex)
	if _, changed, err := provider.SetModelID(s.Model, "nickname"); err != nil || !changed {
		t.Fatalf("alias: %v", err)
	}
	s.Model = "demo/nickname"
	if p := plan(t, s); p.Model != "demo-model" {
		t.Fatalf("sent alias %q", p.Model)
	}
	if err := provider.SetUpstreamName(s.Model, "vendor-name"); err != nil {
		t.Fatal(err)
	}
	if p := plan(t, s); p.Model != "vendor-name" {
		t.Fatalf("ignored wire name %q", p.Model)
	}
	s.Mode, s.KeyID = viaGateway, ""
	if p := plan(t, s); p.Model != s.Model {
		t.Fatal("lost gateway name")
	}
}

func TestGatewayKeyCreatedOnlyAfterConfirmation(t *testing.T) {
	s := example(t, codex)
	s.Mode, s.KeyID = viaGateway, ""
	if err := settings.SetLocalKey(true); err != nil {
		t.Fatal(err)
	}
	p := plan(t, s)
	absent(t, filepath.Join(settings.Dir(), "local-key"))
	if err := Apply(s, p.Revision); err != nil {
		t.Fatal(err)
	}
	written := read(t, p.File)
	if key := gateway.LocalKey(); key == "" || !strings.Contains(written, key) ||
		strings.Contains(written, alpha) || strings.Contains(written, beta) {
		t.Fatal("wrong local credential")
	}
}

func TestProviderRequirements(t *testing.T) {
	s := example(t, claude)
	p := provider.Provider{ID: "limited", Name: "Limited", Key: alpha, KeyProtocol: provider.Responses, Models: []string{"one"}, ListOff: true,
		Anthropic: "https://api.anthropic.com", Responses: "https://open.example.invalid/v1", Keys: []provider.KeyAccount{{Key: beta, Protocol: provider.Anthropic}}}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	s.Model, s.KeyID = "limited/one", provider.KeyID(alpha)
	rejected(t, s, "key-model")
	s.KeyID = provider.KeyID(beta)
	path := apply(t, s).File
	if now := read(t, path); !strings.Contains(now, "ANTHROPIC_API_KEY") || strings.Contains(now, "ANTHROPIC_AUTH_TOKEN") {
		t.Fatal("wrong authentication header")
	}
	p.Headers = map[string]string{"X-Organization": "example"}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	rejected(t, s, "gateway-required")
}

func TestRestoreAfterProviderRemoval(t *testing.T) {
	s := example(t, claude)
	p := apply(t, s)
	if err := provider.Delete("demo"); err != nil {
		t.Fatal(err)
	}
	if c, err := List(claude); err != nil || c.Current == nil {
		t.Fatal("lost undo after provider removal")
	}
	apply(t, Selection{Client: claude, Mode: restore})
	absent(t, p.File)
}

func TestLinkedAndDamagedFiles(t *testing.T) {
	s := example(t, codex)
	path, state, err := paths(codex)
	if err != nil {
		t.Fatal(err)
	}
	write(t, state, "not a record")
	rejected(t, s, "backup")
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target")
	write(t, target, "# unrelated")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Skip("file links unavailable")
	}
	rejected(t, s, "read")
	if read(t, target) != "# unrelated" {
		t.Fatal("wrote through a file link")
	}
}
