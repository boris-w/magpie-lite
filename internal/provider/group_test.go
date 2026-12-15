package provider

import (
	"maps"
	"slices"
	"testing"
)

// A group takes images when one of its members does: the gateway gives an
// image to the members that see it (#756: an auto group of DeepSeek V4.1
// Flash with one text-only member turned every image away).
func TestGroupImages(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	no, yes := false, true
	e := func(p, m string, images bool, in *bool) Entry {
		return Entry{ID: p + "/" + m, Model: m, Name: m, Provider: &Provider{ID: p}, Images: images, ImageInput: in}
	}
	gs := groupEntries([]Entry{
		e("a", "kimi-k3", true, nil), e("b", "kimi-k3", true, nil),
		e("a", "glm-5.3", true, nil), e("b", "glm-5.3", false, nil),
		e("a", "deepseek-v4.1-flash", false, &no), e("b", "deepseek-v4.1-flash", true, &yes),
		e("a", "glm-5.2", false, &no), e("b", "glm-5.2", false, &no),
	})
	got := map[string]bool{}
	for _, g := range gs {
		got[g.ID] = g.Images
	}
	want := map[string]bool{
		AutoPrefix + "kimi-k3": true, AutoPrefix + "glm-5.3": true,
		AutoPrefix + "deepseek-v4.1-flash": true, AutoPrefix + "glm-5.2": false,
	}
	if !maps.Equal(got, want) {
		t.Errorf("%v", got)
	}
}

func TestGroupImagesFromAMemberThatSees(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	yes := true
	entries := []Entry{
		{ID: "a/m", Model: "m", Provider: &Provider{ID: "a"}, Images: true, ImageInput: &yes},
		{ID: "b/m", Model: "m", Provider: &Provider{ID: "b"}, Images: true},
	}
	groups := groupEntries(entries)
	if len(groups) != 1 || !groups[0].Images || groups[0].ImageInput == nil || !*groups[0].ImageInput {
		t.Fatalf("group with a member that sees lost images: %+v", groups)
	}
}

// A group takes every kind a member takes, not text and image alone
// (#2898, #6135), and says nothing of the kinds when no member did.
func TestGroupInputsAreItsMembers(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	entries := []Entry{
		{ID: "a/m", Model: "m", Provider: &Provider{ID: "a"}, Images: true, Inputs: []string{"text", "image"}, Outputs: []string{"text"}},
		{ID: "b/m", Model: "m", Provider: &Provider{ID: "b"}, Images: true, Inputs: []string{"text", "image", "video"}, Outputs: []string{"text"}},
		{ID: "a/n", Model: "n", Provider: &Provider{ID: "a"}},
		{ID: "b/n", Model: "n", Provider: &Provider{ID: "b"}},
	}
	got := map[string]Entry{}
	for _, g := range groupEntries(entries) {
		got[g.Model] = g
	}
	if g := got["m"]; !slices.Equal(g.Inputs, []string{"text", "image", "video"}) || !slices.Equal(g.Outputs, []string{"text"}) {
		t.Errorf("group of m takes %v, gives %v", g.Inputs, g.Outputs)
	}
	if g, ok := got["n"]; !ok || g.Inputs != nil || g.Outputs != nil {
		t.Errorf("group of n, no member said of: %+v (%v)", g, ok)
	}
}

// A group keeps what Kimi Code's list says of its models (always thinks,
// loads tools mid-conversation, its default effort) when every member says
// it, and has none of it when one member doesn't (jiabubu on Discord: a Kimi
// model put in a group lost always_thinking and dynamically_loaded_tools in
// Kimi Code).
func TestGroupSharesKimiFacts(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	e := func(p, m string, always, dynamic bool, def string) Entry {
		return Entry{ID: p + "/" + m, Model: m, Name: m, Provider: &Provider{ID: p}, Reasoning: true,
			Efforts: []string{"low", "medium", "high"}, AlwaysThinks: always, DynamicTools: dynamic, DefaultEffort: def}
	}
	type facts struct {
		always, dynamic bool
		def             string
	}
	got := map[string]facts{}
	for _, g := range groupEntries([]Entry{
		e("kimi-code", "kimi-k3", true, true, "high"), e("kimi-code-cn", "kimi-k3", true, true, "high"),
		e("kimi-code", "kimi-k2.7", true, true, "high"), e("or", "kimi-k2.7", false, false, ""),
		e("kimi-code", "kimi-k2.8", true, false, "medium"), e("kimi-code-cn", "kimi-k2.8", true, true, "high"),
	}) {
		got[g.ID] = facts{g.AlwaysThinks, g.DynamicTools, g.DefaultEffort}
	}
	want := map[string]facts{
		AutoPrefix + "kimi-k3":   {true, true, "high"},
		AutoPrefix + "kimi-k2.7": {},
		AutoPrefix + "kimi-k2.8": {always: true},
	}
	if !maps.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
