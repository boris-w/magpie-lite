package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func fixture(id string) Provider {
	return Provider{ID: id, Name: id, Protocol: Chat, BaseURL: "https://example.org/", Key: "fixture-provider-secret", Models: []string{"m", "org/other"}}
}
func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "nested", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func TestStore(t *testing.T) {
	s := newStore(t)
	init := s.Load()
	if init.AdminKey == init.GatewayKey || init.GatewayKey == "" {
		t.Fatal("keys are not unique")
	}
	if err := s.Save(Settings{Revision: 1, Providers: []Provider{fixture("a")}}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(s.file); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		t.Fatalf("private file: %v %v", info, err)
	}
	c := s.Load()
	if c.Providers[0].BaseURL != "https://example.org/v1" {
		t.Fatal("missing API version")
	}
	b, _ := json.Marshal(c.Redacted())
	for _, secret := range []string{c.AdminKey, c.GatewayKey, c.Providers[0].Key} {
		if strings.Contains(string(b), secret) {
			t.Fatal("console exposed a key")
		}
	}
	edit := c.Redacted()
	edit.Providers[0].Name = "after"
	if err := s.Save(edit); err != nil {
		t.Fatal(err)
	}
	if c.Providers[0].Name != "a" {
		t.Fatal("previous snapshot mutated")
	}
	if s.Load().Providers[0].Key != fixture("a").Key {
		t.Fatal("editing lost a stored key")
	}
	if err := s.Save(c.Redacted()); !errors.Is(err, ErrConflict) {
		t.Fatal("accepted stale update")
	}
	if err := s.Rotate(s.Load().Revision); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(s.file)
	if err != nil {
		t.Fatal(err)
	}
	next := reopened.Load()
	if next.AdminKey != init.AdminKey || next.GatewayKey == init.GatewayKey || !reflect.DeepEqual(next, s.Load()) {
		t.Fatal("rotation or restart changed state")
	}
	edit = next.Redacted()
	edit.Providers[0].KeepKey = false
	if err := reopened.Save(edit); err != nil || reopened.Load().Providers[0].Key != "" {
		t.Fatal("key removal failed")
	}
}

func TestBrokenOrChangedConfigIsNeverReplaced(t *testing.T) {
	for _, contents := range []string{"", `{"providers":[`, "{}", "null", `{"unexpected":"value"}`, `{} {}`} {
		s := newStore(t)
		orig := s.Load()
		if err := os.WriteFile(s.file, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if err := s.Save(orig.Redacted()); !errors.Is(err, ErrConflict) {
			t.Fatal("accepted concurrent disk changes")
		}
		if s.Load() != orig {
			t.Fatal("published an unsaved snapshot")
		}
		if _, err := Open(s.file); err == nil {
			t.Fatal("accepted invalid configuration")
		}
		b, _ := os.ReadFile(s.file)
		if string(b) != contents {
			t.Fatal("invalid file was overwritten")
		}
	}
}

func TestEndpointAndKeyScope(t *testing.T) {
	c := &Config{Settings: Settings{Providers: []Provider{fixture("a")}}}
	if err := c.Providers[0].Prepare(nil); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{"http://example.org", "ftp://localhost", "https://me:secret@example.org", "https://example.org/?q=secret", "https://example.org/#fragment", "https://example.org/v1/messages", "https://example.org/../v1", "https://example.org/v1/../foo", "relative"} {
		p := fixture("a")
		p.BaseURL = url
		if err := p.Prepare(nil); err == nil {
			t.Errorf("invalid endpoint accepted %q", url)
		}
	}
	for _, url := range []string{"http://localhost:11434", "http://127.0.0.1:11434/v1/", "http://[::1]:11434/v1", "https://relay.example.org/openai/v1"} {
		p := fixture("a")
		p.BaseURL = url
		if err := p.Prepare(nil); err != nil {
			t.Errorf("%q rejected %v", url, err)
		}
	}
	for _, change := range []func(*Provider){
		func(p *Provider) { p.BaseURL = "https://other.example.org" },
		func(p *Provider) { p.BaseURL += "/other" },
		func(p *Provider) { p.Protocol = Anthropic },
		func(p *Provider) { p.ID = "different" },
	} {
		p := c.Redacted().Providers[0]
		change(&p)
		if err := p.Prepare(c); err == nil || p.Key != "" {
			t.Fatal("retained a key across identity change")
		}
	}
}

func TestResolve(t *testing.T) {
	s := newStore(t)
	st := Settings{Revision: 1, Providers: []Provider{fixture("a"), fixture("b")}, Routes: []Route{{Name: "daily", Targets: []string{"b/m", "a/org/other"}}}}
	if err := s.Save(st); err != nil {
		t.Fatal(err)
	}
	check := func(name string, expect error, want ...string) {
		t.Helper()
		ts, err := s.Load().Resolve(name)
		if !errors.Is(err, expect) {
			t.Fatalf("resolve %s: %v, want %v", name, err, expect)
		}
		var names []string
		for _, x := range ts {
			names = append(names, x.ID())
		}
		if !reflect.DeepEqual(names, want) {
			t.Fatalf("resolve %s: %v, want %v", name, names, want)
		}
	}
	check("m", ErrAmbiguous)
	check("unknown", ErrUnknown)
	check("a/unknown", ErrUnknown)
	check("a/org/other", nil, "a/org/other")
	check("daily", nil, "b/m", "a/org/other")
	edit := s.Load().Redacted()
	edit.Providers[1].Disabled = true
	if err := s.Save(edit); err != nil {
		t.Fatal(err)
	}
	check("daily", nil, "a/org/other")
	check("m", nil, "a/m")
	check("b/m", ErrUnknown)
	edit = s.Load().Redacted()
	edit.Providers[0].Disabled = true
	if err := s.Save(edit); err != nil {
		t.Fatal(err)
	}
	check("daily", ErrOffline)
}
func TestValidation(t *testing.T) {
	s := newStore(t)
	for _, name := range []string{"", "/", "a//b", "..", "../m", "x?q", "a#b", "a b", "\n", "x%2fhi", "a\\b"} {
		if ValidModel(name) {
			t.Errorf("accepted model %q", name)
		}
	}
	for _, route := range []Route{
		{Name: "m", Targets: []string{"a/m"}},
		{Name: "test", Targets: []string{"a/nonexistent"}},
		{Name: "test", Targets: []string{"a/m", "a/m"}},
		{Name: "test"},
		{Name: "test/foo", Targets: []string{"a/m"}},
	} {
		if err := s.Save(Settings{Revision: 1, Providers: []Provider{fixture("a")}, Routes: []Route{route}}); err == nil {
			t.Fatalf("invalid route accepted: %v", route)
		}
	}
	if err := s.Save(Settings{Revision: 1, Providers: []Provider{fixture("a"), fixture("a")}}); err == nil {
		t.Fatal("accepted duplicate ID")
	}
	if s.Load().Revision != 1 {
		t.Fatal("invalid updates published")
	}
}

func TestConcurrentUpdates(t *testing.T) {
	s := newStore(t)
	var wg sync.WaitGroup
	result := make(chan error, 16)
	for range 16 {
		wg.Add(1)
		go func() { defer wg.Done(); _ = s.Load().Redacted(); result <- s.Rotate(1) }()
	}
	wg.Wait()
	close(result)
	ok := 0
	for err := range result {
		if err == nil {
			ok++
		} else if !errors.Is(err, ErrConflict) {
			t.Fatal(err)
		}
	}
	if ok != 1 || s.Load().Revision != 2 {
		t.Fatalf("applied %d edits", ok)
	}
}
