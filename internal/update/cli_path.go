package update

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yetone/magpie/internal/appdir"
)

// The `magpie` command in a terminal (PAMI on Discord: a way in the app to
// put it there, and to see whether it is). install.sh links it, Homebrew
// links it, but the app downloaded from the site — and every Windows one —
// leaves a terminal without it. Settings' Command line says, for each shell
// a terminal may open, which magpie its `magpie` runs, and puts this app's
// there when the user asks: a link in a folder already on PATH (the one
// whose magpie runs first, when that one is another copy, or ~/.local/bin
// and the like), on Windows the app's folder put first in the user's PATH.
// A shell profile is written only for the shell the user picks, and only
// with one line that puts ~/.local/bin on its PATH.
//
// Another magpie's version is read from its .app's Info.plist or its
// Homebrew Cellar folder, never by running it: `magpie version` migrates
// the settings first (see StaleCLI).

// Program is this magpie by a path that stays put: what a link, or an
// agent's config that starts magpie, should name (cliProgram).
func Program() (string, error) { return cliProgram() }

// cliProgram is the program a link should point at: the running one, or
// what stays put when it is replaced — Homebrew's opt link for a Cellar
// build, the AppImage for one run from its mount.
func cliProgram() (string, error) {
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

// A Windows app not named magpie.exe — the site's download is
// magpie-windows-amd64.exe (#942) — is given a magpie.cmd beside it that
// runs it, since a terminal looks for `magpie` by that name only. It names
// the program by its folder (%~dp0) and file name, which an update keeps:
// it replaces the program where it is, under its name.

// shimName is the file a shim is written to.
const shimName = "magpie.cmd"

// shimText is the magpie.cmd that runs the program exe in its folder.
func shimText(exe string) string {
	name := filepath.Base(strings.ReplaceAll(exe, `\`, "/"))
	return "@echo off\r\nrem added by magpie (Settings > Command line): the magpie command runs " + name + " in this folder\r\n\"%~dp0" + name + "\" %*\r\n"
}

// needsShim says whether the program exe can't be run as `magpie` by its
// own name.
func needsShim(exe string) bool {
	return !strings.EqualFold(filepath.Base(strings.ReplaceAll(exe, `\`, "/")), "magpie.exe")
}

// writeShim writes the magpie.cmd for exe beside it, when its name needs
// one; it is the file's path, "" when none was needed.
func writeShim(exe string) (string, error) {
	if !needsShim(exe) {
		return "", nil
	}
	p := filepath.Join(filepath.Dir(exe), shimName)
	if b, err := os.ReadFile(p); err == nil && string(b) == shimText(exe) {
		return p, nil
	}
	if err := os.WriteFile(p, []byte(shimText(exe)), 0o755); err != nil {
		return "", fmt.Errorf("writing %s, which runs %s as magpie: %w", p, filepath.Base(exe), err)
	}
	return p, nil
}

// pathFirst is the PATH value v (Windows', ;-separated) with dir first and
// nowhere else.
func pathFirst(v, dir string) string {
	same := func(d string) bool {
		return strings.EqualFold(strings.TrimRight(strings.TrimSpace(d), `\`), strings.TrimRight(dir, `\`))
	}
	out := []string{dir}
	for _, d := range strings.Split(v, ";") {
		if strings.TrimSpace(d) != "" && !same(d) {
			out = append(out, d)
		}
	}
	return strings.Join(out, ";")
}
