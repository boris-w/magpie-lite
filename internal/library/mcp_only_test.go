package library

import (
	"slices"
	"testing"
)

// The problems a change to the servers alone leaves standing: its own,
// and the others' as the last whole change found them.
func TestServerChangeKeepsOtherProblems(t *testing.T) {
	was := []Problem{{Agent: "claude", What: "skill:a", Error: "x"}, {Agent: "claude", What: "mcp:fs", Error: "y"},
		{Agent: "codex", What: "mcp", Error: "z"}, {Agent: "claude", What: "project:/p", Error: "w"},
		{Agent: "codex", What: "skill:b", Error: "v"}}
	now := []Problem{{Agent: "codex", What: "mcp:gs", Error: "u"}}
	got := (&Result{Problems: now, mcpOnly: true}).Standing(was)
	want := []Problem{was[0], was[4], now[0]}
	if !slices.Equal(got, want) {
		t.Fatalf("standing after a servers' change: %v, want %v", got, want)
	}
	if got := (&Result{Problems: now}).Standing(was); !slices.Equal(got, now) {
		t.Fatalf("standing after a whole change: %v", got)
	}
}
