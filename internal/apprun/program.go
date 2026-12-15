package apprun

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yetone/magpie/internal/appdir"
)

// Program returns a stable path for the Library to recognize this program.
func Program() (string, error) {
	if a := os.Getenv("APPIMAGE"); a != "" && runtime.GOOS == "linux" {
		return a, nil
	}
	// a Nix or Guix package: its wrapper, by the profile's link
	if p := appdir.Launcher(); p != "" {
		return p, nil
	}
	exe, err := Executable()
	if err != nil {
		return "", err
	}
	if i := strings.Index(filepath.ToSlash(exe), "/Cellar/magpie/"); i > 0 {
		opt := filepath.Join(exe[:i], "opt", "magpie", "bin", "magpie")
		if sameFile(opt, exe) {
			return opt, nil
		}
	}
	return exe, nil
}

func sameFile(a, b string) bool {
	sa, err := os.Stat(a)
	if err != nil {
		return false
	}
	sb, err := os.Stat(b)
	return err == nil && os.SameFile(sa, sb)
}
