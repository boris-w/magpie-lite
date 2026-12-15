package library

import (
	"strings"

	"github.com/yetone/magpie/internal/apprun"
)

// selfExe is this magpie by a path that stays put; a var for tests.
var selfExe = apprun.Program

// ownServer is whether s is magpie's own: `mcp …` run by a magpie binary,
// this computer's or another's.
func ownServer(s *Server) bool {
	return !s.Remote() && len(s.Args) > 0 && s.Args[0] == "mcp" && magpieBinary(s.Command)
}

// magpieBinary is whether cmd names a magpie program, by a path of any
// system's: magpie, magpie.exe, magpie-windows-amd64.exe, the AppImage.
func magpieBinary(cmd string) bool {
	base := strings.ToLower(cmd[strings.LastIndexAny(cmd, `/\`)+1:])
	base = strings.TrimSuffix(base, ".exe")
	return base == magpieCommand || strings.HasPrefix(base, magpieCommand+"-")
}
