package appdir

import (
	"path/filepath"
)

// ClaudeDirIn is ClaudeDir with home as the user's home folder.
func ClaudeDirIn(home string) string {
	if d := Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	return filepath.Join(home, ".claude")
}
