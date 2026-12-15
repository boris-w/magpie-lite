package proc

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// claudeName is claude's program name on this system: claude.exe, a file
// Windows runs by its extension, or claude with the execute bit.
func claudeName() string {
	if runtime.GOOS == "windows" {
		return "claude.exe"
	}
	return "claude"
}

func writeProgram(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// claudeDesktopAt lays out Claude Desktop's Windows install under root as
// Squirrel makes it (%LOCALAPPDATA%\AnthropicClaude, read from a real
// 18.35363.2 install): the stub and Update.exe, and app-<version> with
// the app's claude.exe and resources\app.asar. It is the app's folder and
// the stub's.
func claudeDesktopAt(t *testing.T, root string) (app, stub string) {
	t.Helper()
	stub = filepath.Join(root, "AnthropicClaude")
	app = filepath.Join(stub, "app-18.35363.2")
	writeProgram(t, filepath.Join(app, claudeName()))
	writeProgram(t, filepath.Join(app, "resources", "app.asar"))
	writeProgram(t, filepath.Join(app, "squirrel.exe"))
	writeProgram(t, filepath.Join(stub, claudeName()))
	writeProgram(t, filepath.Join(stub, "Update.exe"))
	return app, stub
}

// Claude Desktop is told by where its claude.exe is, not by its name:
// Claude Code's own claude.exe, by the native installer, npm or a
// folder named like the app's, is Claude Code.
func TestClaudeDesktop(t *testing.T) {
	root := t.TempDir()
	app, stub := claudeDesktopAt(t, root)
	plain := filepath.Join(root, "bin", "claude.exe")
	writeProgram(t, plain)
	npm := filepath.Join(root, "npm", "node_modules", "@anthropic-ai", "claude-code", "bin", "claude.exe")
	writeProgram(t, npm)
	os.MkdirAll(filepath.Join(root, "npm", "node_modules", "@anthropic-ai", "claude-code", "bin", "resources"), 0o755)
	// an Update.exe beside a claude.exe with no app folder: not Squirrel's
	lone := filepath.Join(root, "lone", "claude.exe")
	writeProgram(t, lone)
	writeProgram(t, filepath.Join(root, "lone", "Update.exe"))
	// another program of the app's isn't claude
	other := filepath.Join(app, "chrome-native-host.exe")
	writeProgram(t, other)
	for _, c := range []struct {
		path string
		want bool
	}{
		{filepath.Join(app, claudeName()), true},
		{filepath.Join(stub, claudeName()), true},
		{filepath.Join(app, "Claude.EXE"), true},
		{`C:\Program Files\WindowsApps\Claude_1.0.0.0_x64__pzs8sxrjxfjjc\app\claude.exe`, true},
		{`C:\Program Files\WindowsApps\AnthropicPBC.Claude_1.0.0.0_x64__abc\app\claude.exe`, true},
		{plain, false},
		{npm, false},
		{lone, false},
		{other, false},
		{filepath.Join(root, "nowhere", "claude.exe"), false},
	} {
		if got := ClaudeDesktop(c.path); got != c.want {
			t.Errorf("ClaudeDesktop(%s) = %v, want %v", c.path, got, c.want)
		}
	}
}
