package dirent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Every 15 s Sessions poll lists every Codex day folder and Claude Code
// project again, ~18k files in a few hundred folders, and those listings
// were ~70% of the poll's CPU (~115 ms a poll on a real history) while
// nothing in them had changed. A folder under a root someone Watches is
// listed again only when the system said something in it changed since
// its last listing (FSEvents on macOS), and otherwise is its last listing,
// as it was. Where there is no such watch, every Stats lists the folder.
//
// The system's word comes a moment late, so Watch waits until every
// change made before it is heard: it writes a file of its own in a new
// folder the watch covers, and the system tells changes in the order they were
// made, so once that write is heard so is every one before it. Anything
// the watch can't vouch for (it dropped events, a root was moved or
// replaced, a volume came or went, a wait ran out, it hasn't started)
// lists again, and so
// does a listing older than listedFor, should an event never come.
var watched struct {
	sync.Mutex
	roots   []watchRoot
	seq     uint64             // counts listings begun and changes heard
	all     uint64             // seq when everything last changed
	dirty   map[string]uint64  // a folder's seq when it last changed
	at      map[uintptr]listed // a listing's seq and time, by its array
	since   uint64             // seq when the watch last started
	active  bool
	tried   map[string]bool // roots asked for
	synced  time.Time       // when every change before was last heard
	vouched int             // the number of the last probe whose write was heard
	probe   probe
}

type watchRoot struct {
	given, real string
	dev         uint64
	fi          os.FileInfo // the folder the watch began on
}

// probe is the folder Watch writes in to know every change before is
// heard, and the wait for that write's word.
type probe struct {
	dir, real string
	dev       uint64
	n         int
	want      string // the folder whose word the wait is for
	heard     chan struct{}
}

type listed struct {
	seq    uint64
	when   time.Time
	newest int64 // the newest Mod of its files
}

func within(dir, root string) bool {
	return dir == root || strings.HasPrefix(dir, root) && (strings.HasSuffix(root, string(filepath.Separator)) || dir[len(root)] == filepath.Separator)
}

// heard is the system's word that something in each folder of paths
// changed, or, with all, that anything may have.
func heard(paths []string, all bool) {
	watched.Lock()
	defer watched.Unlock()
	watched.seq++
	if ch := watched.probe.heard; ch != nil && slices.Contains(paths, watched.probe.want) {
		close(ch)
		watched.probe.heard = nil
	}
	if all || len(watched.dirty) > 1<<14 {
		watched.all = watched.seq
		watched.dirty = nil
		if all {
			return
		}
	}
	if watched.dirty == nil {
		watched.dirty = map[string]uint64{}
	}
	for _, p := range paths {
		p = filepath.Clean(p)
		watched.dirty[p] = watched.seq
		for _, r := range watched.roots {
			if r.given != r.real && within(p, r.real) {
				watched.dirty[r.given+p[len(r.real):]] = watched.seq
			}
		}
	}
}
