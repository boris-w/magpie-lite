package gateway

import (
	"github.com/yetone/magpie/internal/lazyre"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/yetone/magpie/internal/redact"
)

// logSafe is s for app.log: secrets out (redact.Scrub), this user's home
// folder and any other home folder in it written ~, its spaces
// collapsed, and only its start and end kept when it is long.
func logSafe(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = homeSafe(s)
	s = redact.Scrub(s)
	const head, tail = 300, 500
	if len(s) > head+tail {
		i := head
		for i > 0 && !utf8.RuneStart(s[i]) {
			i--
		}
		s = s[:i] + " " + clipTail(s, tail)
	}
	return s
}

// homeSafe writes ~ for this user's home folder in s, in each of its
// spellings, and for any other home folder (homePath).
func homeSafe(s string) string {
	if home, err := os.UserHomeDir(); err == nil && len(home) > 1 {
		for _, h := range []string{home, filepath.ToSlash(home), strings.ReplaceAll(home, "/", `\`)} {
			s = strings.ReplaceAll(s, h, "~")
		}
	}
	return homePath.ReplaceAllString(s, "~")
}

// homePath is a user's home folder in a path, on Windows, a Mac or
// Linux, with either slash: what follows it is kept, the user's name not.
var homePath = lazyre.New(`(?i)(?:\b[a-z]:)?[\\/]+(?:users|home)[\\/]+[^\\/\s"'│:]+`)
