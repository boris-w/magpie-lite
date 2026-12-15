package proc

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/settings"
)


// ErrNoWSLDistro is what a wsl.exe start ends with, unrun, while Windows
// has no WSL distro registered for this user: there is nothing it could
// list or run, and on a computer without WSL's package Windows' own
// wsl.exe answers each run with a console window of its own asking to
// install it (TraderX219 on X: one every 20 to 30 seconds).
var ErrNoWSLDistro = errors.New("not run: WSL has no distribution installed")

// ErrWSLNeedsUpdate is what a wsl.exe start ends with, unrun, for a while
// after wsl.exe said WSL must be installed or updated (WSLSaid): each run
// would put the same window up again.
var ErrWSLNeedsUpdate = errors.New("not run: wsl.exe said lately that WSL must be updated (wsl.exe --update)")

// wslOff refuses cmd when it is wsl.exe and Settings' Detect agents in WSL
// is off (#1264). Every command magpie starts is made here, so this is the
// one place that holds for all of them: a request's Claude Code stand-in
// and classifier asked wsl.exe which distros run past the gates in agent
// and wslrun, and on a computer without WSL Windows' own wsl.exe answers
// each ask with a console window offering to install it, one per request
// (#4872).
//
// For the same window it is refused with detection on too: while the
// registry says no distro is registered (wslRegistered), and for
// wslUpdateAge after wsl.exe said WSL must be updated (WSLSaid).
func wslOff(cmd *exec.Cmd, name string) {
	if !isWSL(name) {
		return
	}
	names, ok := wslRegistered()
	if ok && len(names) == 0 {
		cmd.Err = ErrNoWSLDistro
		return
	}
	if wslUpdateLately(names, ok) {
		cmd.Err = ErrWSLNeedsUpdate
	}
}

// isWSL is whether name is wsl.exe, by name or path, in any case.
func isWSL(name string) bool {
	base := name[strings.LastIndexAny(name, `/\`)+1:]
	return strings.EqualFold(base, "wsl.exe") || strings.EqualFold(base, "wsl")
}

// wslRegistered is the WSL distros registered for this user, as the
// registry has them (HKCU\Software\Microsoft\Windows\CurrentVersion\Lxss,
// a key with a DistributionName for each), read without running wsl.exe;
// ok is false when that can't be told (off Windows, or a read failed), and
// wsl.exe is asked as before. It is read at every start, which costs
// little beside wsl.exe's own: a distro installed later is seen at once.
// A var for tests.
var wslRegistered = registeredDistros

// wslPackage is the installed WSL package's version, as its installer
// registered it (HKLM's Lxss\MSI Version), "" for none or unknown. A var
// for tests.
var wslPackage = wslPackageVersion

// wslUpdateAge is how long wsl.exe isn't run again after it said WSL must
// be updated, unless WSL changes meanwhile (wslSig).
const wslUpdateAge = 6 * time.Hour

// wslUpdatePath, while recent, says wsl.exe answered that WSL must be
// installed or updated: every magpie process (the app, a CLI, the Claude
// Code helper) reads it.
func wslUpdatePath() string { return filepath.Join(settings.Dir(), "wsl-update") }

type wslUpdateMark struct {
	At  time.Time `json:"at"`
	Sig string    `json:"sig"`
}

// wslSig is what the update mark holds of WSL, so that a change to it (the
// package updated or installed, a distro added or removed) has wsl.exe
// asked again at once rather than wslUpdateAge on. "" when the distros
// can't be read: such a mark stands its whole age.
func wslSig(names []string, ok bool) string {
	if !ok {
		return ""
	}
	names = slices.Clone(names)
	slices.Sort(names)
	return wslPackage() + "|" + strings.Join(names, "\n")
}

func wslUpdateLately(names []string, ok bool) bool {
	b, err := os.ReadFile(wslUpdatePath())
	if err != nil {
		return false
	}
	var m wslUpdateMark
	// a mark that doesn't parse isn't one: wsl.exe is asked, and says again
	if json.Unmarshal(b, &m) != nil || m.At.IsZero() {
		return false
	}
	if age := time.Since(m.At); age < 0 || age >= wslUpdateAge {
		return false
	}
	return m.Sig == "" || !ok || m.Sig == wslSig(names, ok)
}
