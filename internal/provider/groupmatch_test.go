package provider

import (
	"slices"
	"strings"
	"testing"
)

func patternHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
}

func routedIDs(t *testing.T, id string) []string {
	t.Helper()
	_, ms, ok := FindGroup(id)
	if !ok {
		t.Fatalf("no %s", id)
	}
	var out []string
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

// A matched member may be switched off, picked, or ruled, like a named one;
// and named at an effort of its own it is not matched again.
func TestGroupPatternMembersOffAndRules(t *testing.T) {
	patternHome(t)
	if err := Save(Provider{ID: "or", Name: "OR", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"a:free", "b:free", "c"}}); err != nil {
		t.Fatal(err)
	}
	if err := SaveGroup(Group{Name: "P", Match: []string{"or/*:free"}, Off: []string{"or/a:free"}, Routing: Ordered,
		Rules: []Rule{{Use: "or/b:free", Tokens: 10}}}); err != nil {
		t.Fatal(err)
	}
	g, _, _ := FindGroup("group/p")
	if !slices.Equal(g.Off, []string{"or/a:free"}) || len(g.Rules) != 1 {
		t.Fatalf("saved: %+v", g)
	}
	if got := routedIDs(t, "group/p"); !slices.Equal(got, []string{"or/b:free"}) {
		t.Fatalf("routed: %v", got)
	}
	// every matched one off is every one off
	g.Off = g.Members
	if err := SaveGroup(g); err == nil || !strings.Contains(err.Error(), "switched off") {
		t.Fatalf("all off: %v", err)
	}
	// a matched one given an effort of its own is named, and not matched again
	g, _, _ = FindGroup("group/p")
	g.RenameMember("or/b:free", "or/b:free:high")
	if err := SaveGroup(g); err != nil {
		t.Fatal(err)
	}
	g, _, _ = FindGroup("group/p")
	if !slices.Equal(g.Members, []string{"or/b:free:high", "or/a:free"}) || !slices.Equal(g.Matched, []string{"or/a:free"}) {
		t.Fatalf("named at an effort: %v matched %v", g.Members, g.Matched)
	}
}

// A pattern that matches nothing leaves the group there, empty but said so;
// a bad one is refused, and a group needs a model or a pattern.
func TestGroupPatternMatchingNothing(t *testing.T) {
	patternHome(t)
	if err := Save(Provider{ID: "or", Name: "OR", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	if err := SaveGroup(Group{Name: "None", Match: []string{"or/*:free"}}); err != nil {
		t.Fatal(err)
	}
	g, ms, ok := FindGroup("group/none")
	if !ok || len(ms) != 0 || len(g.Members) != 0 {
		t.Fatalf("found %v: %+v %v", ok, g, ms)
	}
	if hits := PatternHits(g); len(hits) != 1 || hits[0].Models != 0 {
		t.Fatalf("hits: %+v", hits)
	}
	if err := SaveGroup(Group{Name: "Bad", Match: []string{"re:or/(a"}}); err == nil {
		t.Fatal("a broken regexp was taken")
	}
	if err := SaveGroup(Group{Name: "Empty"}); err == nil {
		t.Fatal("a group of nothing was taken")
	}
	// a pattern never matches a group, nor the group itself
	if err := SaveGroup(Group{Name: "All", Match: []string{"*"}}); err != nil {
		t.Fatal(err)
	}
	if g, _, _ := FindGroup("group/all"); !slices.Equal(g.Members, []string{"or/a"}) {
		t.Fatalf("all: %v", g.Members)
	}
}

func TestPatternSyntax(t *testing.T) {
	for _, c := range []struct {
		p, id string
		ok    bool
	}{
		{"openrouter/*:free", "openrouter/meta/llama-4:free", true},
		{"openrouter/*:free", "openrouter/meta/llama-4", false},
		{"*-free", "opencode-zen/grok-code-free", true},
		{"opencode-zen/*", "opencode-zen/x", true},
		{"opencode-zen/*", "opencode/x", false},
		{"OpenRouter/*", "openrouter/x", true},
		{"re:openrouter/.*:(free|beta)", "openrouter/x:beta", true},
		{"re:openrouter/x", "openrouter/xy", false},
		{"a.b*", "axb-1", false},
	} {
		if got := PatternMatches(c.p, c.id); got != c.ok {
			t.Errorf("%s ~ %s: %v", c.p, c.id, got)
		}
	}
	if IsPattern("openrouter/x:free") || !IsPattern("re:x") || !IsPattern("x*") {
		t.Error("IsPattern")
	}
}

// A re: pattern matches in any case as a glob does, for a group and for a
// provider's auto-include rules alike (both compile through
// compilePattern), and (?-i) inside it makes case matter again.
func TestRegexpPatternIgnoresCase(t *testing.T) {
	for _, c := range []struct {
		p, id string
		ok    bool
	}{
		{"re:openrouter/.*:(free|beta)", "OpenRouter/Meta/Llama-4:FREE", true},
		{"re:GPT-.*", "gpt-5.5", true},
		{"re:gpt-.*", "GPT-5.5", true},
		{"re:(?-i)gpt-.*", "GPT-5.5", false},
		{"re:(?-i)gpt-.*", "gpt-5.5", true},
		{"re:openrouter/(?-i)x", "OPENROUTER/x", true},
		{"re:openrouter/(?-i)x", "openrouter/X", false},
	} {
		if got := PatternMatches(c.p, c.id); got != c.ok {
			t.Errorf("%s ~ %s: %v, want %v", c.p, c.id, got, c.ok)
		}
	}
}

// A re: pattern Go's regexp can't read, a lookahead (maer8824 on Discord:
// glm but not flash), is read as the GUI's preview reads it, so the group
// saves and matches what the preview showed. One Go reads keeps Go's
// reading, and one neither reads is still refused.
func TestRegexpPatternLookahead(t *testing.T) {
	for _, c := range []struct {
		p, id string
		ok    bool
	}{
		{"re:(?!.*flash).*glm.*", "zhipu/glm-4.6", true},
		{"re:(?!.*flash).*glm.*", "zhipu/GLM-4.5-Flash", false},
		{"re:.*glm(?=-4)", "zhipu/glm-4", false},
		{"re:(?-i)(?!.*Flash).*glm.*", "z/glm-flash", true},
		{"re:.*(?<!-air)", "z/glm-4.5-air", false},
		{"re:.*(?<!-air)", "z/glm-4.5", true},
	} {
		if got := PatternMatches(c.p, c.id); got != c.ok {
			t.Errorf("%s ~ %s: %v, want %v", c.p, c.id, got, c.ok)
		}
	}
	if _, err := CleanPatterns([]string{"re:(?!.*flash).*glm.*"}); err != nil {
		t.Errorf("lookahead refused: %v", err)
	}
	if _, err := CleanPatterns([]string{"re:(unclosed"}); err == nil {
		t.Error("an unreadable pattern was kept")
	}
	if _, err := CleanAutoInclude([]string{"re:(?!.*flash).*glm.*"}); err != nil {
		t.Errorf("auto-include lookahead refused: %v", err)
	}
}

// A free: rule is said as a pattern and kept as typed, magpie/ and spaces
// trimmed; one naming nothing, or free: twice, is refused. A provider's
// AutoInclude, over ids alone, reads free: as it did before.
func TestFreeRuleSyntax(t *testing.T) {
	if !IsPattern("free:workbuddy/hy3") || !IsPattern("free:re:workbuddy/hy.*") {
		t.Error("IsPattern")
	}
	got, err := CleanPatterns([]string{" free: magpie/workbuddy/* ", "free:re:workbuddy/hy.*", "free:workbuddy/*"})
	if err != nil || !slices.Equal(got, []string{"free:workbuddy/*", "free:re:workbuddy/hy.*"}) {
		t.Fatalf("clean: %v %v", got, err)
	}
	for _, p := range []string{"free:", "free: ", "free:free:x/*", "free:re:x/(a"} {
		if _, err := CleanPatterns([]string{p}); err == nil {
			t.Errorf("%q taken", p)
		}
	}
	if !PatternMatches("free:workbuddy/*", "workbuddy/hy3") || PatternMatches("free:workbuddy/*", "cline/hy3") {
		t.Error("PatternMatches over a free rule's scope")
	}
	if _, err := CleanAutoInclude([]string{"free:x"}); err == nil {
		t.Error("an auto-include rule over ids took free:x")
	}
}

// A pattern matches the whole provider/model id, so one written over a
// model's name, or a regexp written as grep reads one, matches nothing
// (justforlxz on X: "正则我怎么修改都无法匹配到任何模型"). What was most
// likely meant is offered; the pattern as saved still matches nothing.
func TestPatternMeant(t *testing.T) {
	entries := []Entry{
		{ID: "zhipu/glm-4.6"},
		{ID: "zhipu/glm-4.5-air"},
		{ID: "openrouter/z-ai/glm-4.5-air:free", Free: true},
		{ID: "openai/gpt-5"},
		{ID: "glmhost/qwen3"},
	}
	for _, c := range []struct{ p, meant, models string }{
		{"gpt*", "*/gpt*", "openai/gpt-5"},
		{"re:glm", "re:.*glm.*", "zhipu/glm-4.6 zhipu/glm-4.5-air openrouter/z-ai/glm-4.5-air:free glmhost/qwen3"},
		{"re:glm-4.*", "re:.*glm-4.*", "zhipu/glm-4.6 zhipu/glm-4.5-air openrouter/z-ai/glm-4.5-air:free"},
		{"re:^glm", "re:.*/glm.*", "zhipu/glm-4.6 zhipu/glm-4.5-air openrouter/z-ai/glm-4.5-air:free"},
		{"re:^glm-4\\.6$", "re:.*/glm-4\\.6", "zhipu/glm-4.6"},
		{"re:air$", "re:.*air", "zhipu/glm-4.5-air"},
		{"re:gpt|qwen", "re:.*(?:gpt|qwen).*", "openai/gpt-5 glmhost/qwen3"},
		{"glm.*", "re:.*glm.*", "zhipu/glm-4.6 zhipu/glm-4.5-air openrouter/z-ai/glm-4.5-air:free glmhost/qwen3"}, // typed without its re:
		{"free:glm*", "free:*/glm*", "openrouter/z-ai/glm-4.5-air:free"},
		{"re:^zhipu/glm", "re:zhipu/glm.*", "zhipu/glm-4.6 zhipu/glm-4.5-air"},
		// one that matches already, or nothing however it is read
		{"re:.*glm.*", "", ""},
		{"glm*", "", ""}, // glmhost/qwen3
		{"zhipu/*", "", ""},
		{"re:claude", "", ""},
		{"re:^glm-4\\.6/x$", "", ""},
	} {
		meant, ms := patternMeantIn(entries, c.p)
		if meant != c.meant || strings.Join(ms, " ") != c.models {
			t.Errorf("%q: meant %q %v, want %q [%s]", c.p, meant, ms, c.meant, c.models)
		}
		if meant != "" {
			if _, err := compileRule(meant); err != nil {
				t.Errorf("%q: %q doesn't compile: %v", c.p, meant, err)
			}
			if got := matchesIn(entries, Group{Match: []string{c.p}}); len(got) > 0 {
				t.Errorf("%q: offered %q but matches %v as written", c.p, meant, got)
			}
		}
	}
}
