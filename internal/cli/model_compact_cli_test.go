package cli

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/settings"
)

// magpie model compact off runs Codex's and Claude Code's conversations to
// the model's whole window, on compacts them at the working window again
// (Max on Discord found no way to it but the app's Settings); anything else
// is refused.
func TestModelCompactCmd(t *testing.T) {
	groupsHome(t)
	catalog.Changed = nil // no agent's files are rewritten here
	if err := modelCmd([]string{"compact"}); err != nil {
		t.Fatal(err)
	}
	if err := modelCmd([]string{"compact", "off"}); err != nil || !settings.Load().FullContext {
		t.Fatal(err, settings.Load().FullContext)
	}
	if err := modelCmd([]string{"compact"}); err != nil {
		t.Fatal(err)
	}
	if err := modelCmd([]string{"compact", "on"}); err != nil || settings.Load().FullContext {
		t.Fatal(err, settings.Load().FullContext)
	}
	// window: each model's default window (Mahiro on Discord); on and off
	// leave it again
	if err := modelCmd([]string{"compact", "window"}); err != nil || !settings.Load().FullContext || !settings.Load().DefaultWindow {
		t.Fatal(err, settings.Load().FullContext, settings.Load().DefaultWindow)
	}
	if err := modelCmd([]string{"compact"}); err != nil {
		t.Fatal(err)
	}
	if err := modelCmd([]string{"compact", "off"}); err != nil || !settings.Load().FullContext || settings.Load().DefaultWindow {
		t.Fatal(err, settings.Load().FullContext, settings.Load().DefaultWindow)
	}
	if err := modelCmd([]string{"compact", "window"}); err != nil {
		t.Fatal(err)
	}
	if err := modelCmd([]string{"compact", "on"}); err != nil || settings.Load().FullContext || settings.Load().DefaultWindow {
		t.Fatal(err, settings.Load().FullContext, settings.Load().DefaultWindow)
	}
	if err := modelCmd([]string{"full-context", "full"}); err != nil || !settings.Load().FullContext {
		t.Fatal(err, settings.Load().FullContext)
	}
	if err := modelCmd([]string{"compact", "maybe"}); err == nil {
		t.Fatal("took maybe")
	}
}

// magpie model compact-pct claude 65 has Claude Code compact at 65% of its
// window (moooyo on Discord) and no other agent; default takes it away; an
// agent with no knob for it, a percent out of range or a word is refused,
// and changes nothing.
func TestModelCompactPctCmd(t *testing.T) {
	groupsHome(t)
	catalog.Changed = nil
	if err := modelCmd([]string{"compact-pct", "claude", "65"}); err != nil {
		t.Fatal(err)
	}
	if err := modelCmd([]string{"compact-pct", "qwen", "80%"}); err != nil {
		t.Fatal(err)
	}
	if err := modelCmd([]string{"compact-pct", "claude"}); err != nil {
		t.Fatal(err)
	}
	if got := settings.Load().AgentCompactPcts; got["claude"] != 65 || got["qwen"] != 80 || len(got) != 2 {
		t.Fatalf("after claude 65, qwen 80%%: %v", got)
	}
	for _, bad := range [][]string{{"compact-pct"}, {"compact-pct", "opencode", "65"}, {"compact-pct", "claude", "100"}, {"compact-pct", "claude", "-5"}, {"compact-pct", "claude", "half"}} {
		if err := modelCmd(bad); err == nil {
			t.Fatalf("took %v", bad)
		}
	}
	if err := modelCmd([]string{"compact-pct", "claude", "default"}); err != nil {
		t.Fatal(err)
	}
	if got := settings.Load().AgentCompactPcts; got["claude"] != 0 || got["qwen"] != 80 {
		t.Fatalf("after claude default: %v", got)
	}
}

// magpie model compact names an agent with a Long conversations of its
// own, which every agent's doesn't reach, and how to follow it again: in
// Docker, Claude Code kept its own 272K while every agent's was changed
// again and again, and nothing said so (zjy040525 on X).
func TestModelCompactNamesAgentsOwn(t *testing.T) {
	groupsHome(t)
	catalog.Changed = nil
	if err := modelCmd([]string{"compact", "claude", "272k"}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"compact"}, {"compact", "off"}, {"compact", "500k"}, {"compact", "on"}} {
		out, err := stdoutOf(t, func() error { return modelCmd(args) })
		if err != nil {
			t.Fatal(args, err)
		}
		if !strings.Contains(out, "claude has its own: compacts at 272K") || !strings.Contains(out, "magpie model compact claude every") {
			t.Errorf("%v doesn't name Claude Code's own:\n%s", args, out)
		}
		if strings.Contains(out, "codex has its own") {
			t.Errorf("%v names Codex, which has none:\n%s", args, out)
		}
	}
	if err := modelCmd([]string{"compact", "claude", "every"}); err != nil {
		t.Fatal(err)
	}
	out, err := stdoutOf(t, func() error { return modelCmd([]string{"compact"}) })
	if err != nil || strings.Contains(out, "has its own") {
		t.Errorf("still names an own after every: %v\n%s", err, out)
	}
}
