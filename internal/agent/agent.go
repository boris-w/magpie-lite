// Package agent describes clients for MCP and skill configuration and gateway statistics.
package agent

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Agent is one supported coding agent.
type Agent struct {
	ID, Name, Icon  string
	Aliases         []string
	UA              []string
	Dir, Path, Home string
	WSL             string
	Gateway         func() string
	shared          string
	Nested          bool
	unreached       error
}

// SharedName is the agent's name over what it keeps where another app of
// its vendor's reads it too (the Library's MCP servers and skills, the
// chats Sessions lists): Cursor for Cursor CLI, whose ~/.cursor the Cursor
// editor shares; Name for any other.
func (a *Agent) SharedName() string {
	if a.shared != "" {
		return a.shared
	}
	return a.Name
}

// DetectedAnswer is Detected, and whether that is known: false when its
// look hasn't answered in detectWait and none has before. Not found and
// unknown then read the same in Detected; what acts on an agent being
// gone (mcp_reap's ending of a dropped server) tells them apart here.
func (a *Agent) DetectedAnswer() (ok, known bool) {
	// Kiro shares a directory with the IDE. oi has no config until its
	// first write. Look up only the file name, never launch either tool.
	if a.ID == "kiro-cli" || a.ID == "oi" {
		_, err := exec.LookPath(a.ID)
		if err == nil || a.ID == "kiro-cli" {
			return err == nil, true
		}
	}
	// A credentials-only directory plus shared skills is not evidence
	// that the client has a configuration here. Only inspect file names.
	if a.ID == "codex" || a.ID == "claude" {
		if entries, err := os.ReadDir(a.Dir); err == nil {
			onlySignIn, found := true, false
			for _, e := range entries {
				switch e.Name() {
				case "auth.json", ".credentials.json":
					found = true
				case "skills":
				default:
					onlySignIn = false
				}
			}
			if found && onlySignIn {
				return false, true
			}
		}
	}
	for _, path := range []string{a.Dir, a.Path} {
		if path == "" {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			return true, true
		} else if !os.IsNotExist(err) {
			return false, false
		}
	}
	return false, true
}

// Taken reports whether something that isn't a folder is where the folder
// p, or one it is in, would be: nothing can be written under it.
func Taken(p string) bool {
	for d := filepath.Clean(p); ; {
		if dir, ok := statKind(d); ok {
			return !dir
		}
		up := filepath.Dir(d)
		if up == d {
			return false
		}
		d = up
	}
}

// FindIn is Find among all, a list of All() the caller has built already.
func FindIn(all []*Agent, q string) (*Agent, error) {
	q = strings.ToLower(strings.TrimSpace(q))
	var prefix []*Agent
	for _, a := range all {
		if strings.EqualFold(a.ID, q) { // codex@wsl:Ubuntu
			return a, nil
		}
		for _, al := range a.Aliases {
			if al == q {
				return a, nil
			}
		}
		if strings.HasPrefix(a.ID, q) || strings.HasPrefix(strings.ToLower(a.Name), q) {
			prefix = append(prefix, a)
		}
	}
	switch len(prefix) {
	case 1:
		return prefix[0], nil
	case 0:
		return nil, fmt.Errorf("unknown agent %q (try: %s)", q, strings.Join(ids(all), ", "))
	}
	return nil, fmt.Errorf("%q is ambiguous: %s", q, strings.Join(ids(prefix), ", "))
}

func ids(as []*Agent) []string {
	s := make([]string, len(as))
	for i, a := range as {
		s[i] = a.ID
	}
	sort.Strings(s)
	return s
}
