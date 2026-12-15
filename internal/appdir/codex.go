package appdir

import (
	"path/filepath"
)

// CodexHomeIn is CodexHome with home as the user's home folder.
func CodexHomeIn(home string) string {
	if d := Getenv("CODEX_HOME"); d != "" {
		return d
	}
	return filepath.Join(home, ".codex")
}
