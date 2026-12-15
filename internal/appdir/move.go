package appdir

// Moving magpie's folders to another disk (CHENGJIAHEGOXIS on X: from the
// Mac's own disk to an external SSD; buhaodeshiyehao on X: personal data
// kept on another disk). The folder magpie keeps its files in (Config) and
// the one for what it can fetch again (Cache) go into a folder named
// "magpie" in the one the user picks, as config and cache, and where each
// was is left a link to it: a symlink, or on Windows a junction when the
// user may not make symlinks (#973). Nothing else changes: every path magpie
// reads is the one it always was, and so is every path magpie has written
// into an agent's config, a skill link or an MCP server's command, all of
// which keep working through the link.
//
// A move is never made under a running magpie: the app asks for it
// (AskMove), quits, and the magpie it starts again makes it (MovePending,
// from the cli's startUp, once the one it replaces has exited and before
// anything is read or written). `magpie data move` makes it at once when no
// magpie answers at the gateway's address. Within one disk it is a rename;
// across disks a copy, and what was here is deleted only once the link is
// in place. A copy that fails (the disk full, a file unreadable) is deleted
// and everything stays where it was.
//
// Moving back (AskMove("")) copies the files home and takes the link away.
//
// The other disk unplugged is not a new magpie: a link that leads nowhere
// is Unreachable, and main stops with that error rather than start an
// empty setup in its place, which would read as everything lost and then
// be written over by whatever the user did next (#989). Connecting the
// disk again is the fix; the files never left it.
//
// A portable magpie isn't moved: its data folder is already wherever the
// user puts magpie.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// MoveName is the folder made in the one the user picks: config and cache
// go into it.
const MoveName = "magpie"

// Target is the folder magpie's folders go into when the user picks dir,
// checked: an absolute folder that is there and can be written in, whose
// "magpie" folder is empty or not there yet (or is where they are now),
// and that is neither in magpie's folders nor holds them. "" is home.
func Target(dir string) (string, error) {
	if Portable() != "" {
		return "", errors.New("this magpie is portable: its files are in the data folder beside it, which moves with it")
	}
	if dir == "" {
		if _, ok := linkOf(Config()); !ok {
			if _, ok := linkOf(Cache()); !ok {
				return "", errors.New("magpie's files are in their default folder already")
			}
		}
		return "", nil
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("%s is not an absolute path", dir)
	}
	dir = filepath.Clean(dir)
	fi, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("%s is not a folder", dir)
	}
	if err := canWrite(dir); err != nil {
		return "", err
	}
	root := filepath.Join(dir, MoveName)
	if cur, ok := linkOf(Config()); ok && same(filepath.Dir(cur), root) {
		return "", fmt.Errorf("magpie's files are in %s already", root)
	}
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return p
	}
	d := real(dir)
	for _, at := range []string{Config(), Cache()} {
		if a := real(at); same(a, d) || within(d, a) {
			return "", fmt.Errorf("%s is in magpie's folder %s", dir, at)
		}
	}
	if err := emptyOrNone(root); err != nil {
		return "", err
	}
	return root, nil
}

// canWrite says whether a file can be made in dir.
func canWrite(dir string) error {
	f, err := os.CreateTemp(dir, ".magpie-write-*")
	if err != nil {
		return fmt.Errorf("can't write in %s: %w", dir, err)
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

// emptyOrNone is nil when dir isn't there or is an empty folder.
func emptyOrNone(dir string) error {
	es, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(es) > 0 {
		return fmt.Errorf("%s has files in it already: pick another folder, or empty it", dir)
	}
	return nil
}

// UnreachableError is one of magpie's folders moved to a folder that isn't
// there now: the disk it is on isn't connected.
type UnreachableError struct {
	Link, Target string
}

func (e *UnreachableError) Error() string {
	return fmt.Sprintf("magpie's files were moved to %s, which isn't there now: connect the disk it is on, then open magpie again (%s links to it)", e.Target, e.Link)
}

// Unreachable is an UnreachableError when magpie's folder, or its cache,
// is a link to a folder that isn't there; nil otherwise. main stops on it
// before anything is read or written: magpie started on an empty folder in
// its place would look like a setup lost.
func Unreachable() error {
	for _, at := range []string{Config(), Cache()} {
		// a magpie that died between movable's two renames
		if _, err := os.Lstat(at); errors.Is(err, fs.ErrNotExist) {
			os.Rename(at+checkSuffix, at)
		}
		t, ok := linkOf(at)
		if !ok {
			continue
		}
		if _, err := os.Stat(t); errors.Is(err, fs.ErrNotExist) {
			return &UnreachableError{Link: at, Target: t}
		}
	}
	return nil
}

// linkOf is the folder p links to, absolute, when p is a link (a symlink,
// or a junction on Windows, which Go reports as irregular).
func linkOf(p string) (string, bool) {
	fi, err := os.Lstat(p)
	if err != nil {
		return "", false
	}
	if fi.Mode()&fs.ModeSymlink == 0 && !(runtime.GOOS == "windows" && fi.Mode()&fs.ModeIrregular != 0) {
		return "", false
	}
	t, err := os.Readlink(p)
	if err != nil {
		return "", false
	}
	if runtime.GOOS == "windows" {
		t = strings.TrimPrefix(t, `\??\`)
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(filepath.Dir(p), t)
	}
	return filepath.Clean(t), true
}

// same says whether a and b name one folder.
func same(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
