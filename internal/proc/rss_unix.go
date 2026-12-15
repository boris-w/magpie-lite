//go:build !windows

package proc

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// A resident is a process, its parent and the memory it holds resident,
// in bytes.
type resident struct {
	pid, ppid int
	bytes     int64
}

// rssLongest is how long treeRSS waits for its listing.
var rssLongest = 5 * time.Second

// procResidents reads root's <pid>/stat files. One a process that ended
// meanwhile took with it is left out.
func procResidents(root string, page int64) ([]resident, error) {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var rows []resident
	for _, e := range ents {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, e.Name(), "stat"))
		if err != nil {
			continue
		}
		if r, ok := parseStat(b, page); ok {
			rows = append(rows, r)
		}
	}
	if len(rows) == 0 {
		return nil, errors.New("no process in " + root)
	}
	return rows, nil
}

// parseStat reads a /proc/<pid>/stat line: pid (comm) state ppid ... with
// rss, in pages, the 24th field. comm can hold spaces and parentheses, so
// the fields after it are counted from its last ')'.
func parseStat(b []byte, page int64) (resident, bool) {
	open := bytes.IndexByte(b, '(')
	end := bytes.LastIndexByte(b, ')')
	if open <= 0 || end < open {
		return resident{}, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b[:open])))
	if err != nil || pid <= 0 {
		return resident{}, false
	}
	f := strings.Fields(string(b[end+1:]))
	// f[0] is field 3 (state): ppid is field 4, rss field 24
	if len(f) < 22 {
		return resident{}, false
	}
	ppid, err1 := strconv.Atoi(f[1])
	pages, err2 := strconv.ParseInt(f[21], 10, 64)
	if err1 != nil || err2 != nil || pages < 0 {
		return resident{}, false
	}
	return resident{pid, ppid, pages * page}, true
}

// parseResidents reads ps's lines of "pid ppid rss", rss in KiB.
func parseResidents(out string) []resident {
	var rows []resident
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		kib, err3 := strconv.ParseInt(f[2], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || pid <= 0 || kib < 0 {
			continue
		}
		rows = append(rows, resident{pid, ppid, kib << 10})
	}
	return rows
}

func parseKiB(s string) (int64, bool) {
	kb, err := strconv.ParseInt(s, 10, 64)
	if err != nil || kb <= 0 {
		return 0, false
	}
	return kb << 10, true
}
