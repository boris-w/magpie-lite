package update

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/lazyre"
)

// The Windows app is one exe with no installer, and the site's download
// lands it in Downloads as magpie-windows-amd64.exe. Left there, the Start
// menu shortcut, Open at login and the `magpie` command all name a file
// the user tidies away, and the command came from a magpie.com written
// beside it in Downloads (lucky_eagle_38410 on Discord). So the desktop
// app, opened from a folder downloads land in, installs itself the way a
// Mac app is moved into Applications: it copies itself to
// %LOCALAPPDATA%\Programs\magpie\magpie.exe — the user's own programs
// folder, no administrator — puts that folder on the user's PATH, and
// opens the copy there, which makes the shortcut, Open at login and its
// updates name it. The download is left where it is: it is the user's
// file. Opened again, it opens the installed copy, or puts itself there
// first when it is the newer version.
//
// The first time, before anything is copied, the user is asked where to
// put it (AskFolder, Windows' own dialog in the GUI), with that folder as
// the default (feng_21795_78266 on Discord). A folder other than the
// default is kept in HKCU\Software\magpie (InstallLocation), so a
// download opened later finds it there, never asks again and never moves
// it. A folder the user can't write to is refused with the reason:
// magpie installs for the one user, updates itself without an
// administrator, and its login item and PATH are the user's own, so a
// copy in Program Files would need an administrator for every update.
//
// A copy still named as the site's download (magpie-windows-amd64.exe,
// magpie-windows-amd64 (1).exe) is a download wherever it is kept: a
// browser set to save into D:\下载, or a download moved into a folder of
// the user's own and updated in place there. Run like that, a deleted
// download was a deleted magpie, and each copy opened was an app of its
// own to Windows, with its own Start menu and taskbar entries
// (@XBJNTMs2mDbsvPH on X). So it asks the same question the first time.
// Cancel there is kept (HKCU\Software\magpie, NotInstalled): that copy
// runs where it is from then on and is never asked about again. Outside
// a download folder it is only ever installed through the dialog, which
// the user sees.
//
// It is left alone, and runs where it is as before, when it runs from
// anywhere else under a name of its own (D:\Tools\magpie.exe, a USB
// drive), when it is portable (a data folder or .portable file beside
// it, appdir), or with MAGPIE_NO_INSTALL=1.

// NoInstallEnv, set to 1, keeps a magpie run from Downloads there.
const NoInstallEnv = "MAGPIE_NO_INSTALL"

// What Settle asks of the system; tests set them.
var (
	// installTarget is %LOCALAPPDATA%\Programs\magpie\magpie.exe, "" off
	// Windows
	installTarget = installPath
	// downloadFolder says whether dir is one downloads land in:
	// Downloads, the Desktop or a temporary folder (an exe opened from
	// inside a zip); not a folder inside them, the home folder or
	// Documents
	downloadFolder = isDownloadFolder
	// fileVersion is the version in an exe's resources, 0 when unknown
	fileVersion = exeVersion
	// portableData is a portable magpie's data folder, "" installed
	portableData = appdir.Portable
	// webViewHome is the folder WebView2 keeps an installed magpie's
	// profile in by default, %APPDATA%\<exe name>; "" off Windows
	webViewHome = webViewDefault
	// installCLI puts the installed folder on the user's PATH with the
	// command a terminal runs there
	installCLI = cliPlace
	// recordedDir is the folder the user chose to install in, "" when
	// none was (the default, or a magpie installed before it could be
	// chosen); recordDir keeps it
	recordedDir = readInstallDir
	recordDir   = writeInstallDir
	// declinedExe is the download kept outside a download folder that
	// the user would rather not install (Cancel); declineExe keeps it
	declinedExe = readDeclined
	declineExe  = writeDeclined
)

// downloadName is the name the site's Windows download has, with the
// suffix a browser adds to a second one: magpie-windows-amd64.exe,
// magpie-windows-arm64 (1).exe.
var downloadName = lazyre.New(`(?i)^magpie-windows-(amd64|arm64)\b[^\\/]*\.exe$`)

// isDownload says whether exe is a download Settle installs: one in a
// folder downloads land in, or one kept elsewhere under the download's
// name that the user hasn't declined to install. ask is whether the
// latter can be asked about; it is never installed unasked.
func isDownload(exe string, ask bool) bool {
	if downloadFolder(filepath.Dir(exe)) {
		return true
	}
	if !ask || !downloadName.MatchString(filepath.Base(exe)) {
		return false
	}
	d := declinedExe()
	return d == "" || !samePath(exe, d)
}

// exeName is what the installed copy is called.
const exeName = "magpie.exe"

// installed is where magpie is installed: the folder the user chose, else
// the default; ok is false when neither holds it, and to is then where
// to offer, the folder chosen before first.
func installed() (to string, ok bool) {
	def := installTarget()
	if def == "" {
		return "", false
	}
	var chosen string
	if d := recordedDir(); d != "" && filepath.IsAbs(d) {
		chosen = filepath.Join(d, exeName)
		if exists(chosen) || restoreAside(chosen) {
			return chosen, true
		}
	}
	if exists(def) || restoreAside(def) {
		return def, true
	}
	if chosen != "" {
		return chosen, false
	}
	return def, false
}

// restoreAside puts back the copy an update kept aside of exe when exe is
// gone, and says whether it did: what an update ended between moving the
// running exe aside and moving the new version in left (moveAside, which
// keepAside falls back to and which every update did before it), with
// nothing at the login item's path to start. Of several, the newest.
func restoreAside(exe string) bool {
	if _, err := os.Lstat(exe); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	olds, _ := filepath.Glob(exe + ".old-*")
	olds = append([]string{exe + ".old"}, olds...)
	var best string
	var bestV uint64
	for _, o := range olds {
		fi, err := os.Stat(o)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
			continue
		}
		if v := fileVersion(o); best == "" || v > bestV {
			best, bestV = o, v
		}
	}
	if best == "" {
		return false
	}
	if err := moveIn(best, exe); err != nil {
		log.Printf("install: putting %s back from %s: %v", exe, filepath.Base(best), err)
		return false
	}
	log.Printf("install: %s was missing; put back from %s", exe, filepath.Base(best))
	return true
}

// forwards says whether exe is a download Settle opens the installed
// magpie in place of: nothing is written beside it for a terminal, which
// runs the installed one.
func forwards(exe string) bool {
	if runtime.GOOS != "windows" || os.Getenv(NoInstallEnv) == "1" {
		return false
	}
	to, ok := installed()
	return ok && !samePath(exe, to) && isDownload(exe, true) && portableData() == ""
}

// samePath says whether two paths name the same file, Windows' way: in
// any case.
func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// inFolder says whether path is dir or lies in it, in any case.
func inFolder(path, dir string) bool {
	if dir == "" || !filepath.IsAbs(dir) {
		return false
	}
	rel, err := filepath.Rel(strings.ToLower(filepath.Clean(dir)), strings.ToLower(filepath.Clean(path)))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
