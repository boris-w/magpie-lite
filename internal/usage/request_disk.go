package usage

import (
	"bufio"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
)

// The session files' chunks are kept on disk between runs (requests-v1.bin).
// A started magpie opened every session file's call shard (~15.6k of them)
// and turned each call into a row again before its first Requests page
// could show, and so did a page asked for once two idle minutes had trimmed
// the chunks (#3493). An entry stands for its session file while the file's
// size and mtime are the same, as a call shard does, and the whole file
// while the code that wrote it and what prices and names a call (the
// index's root and meta) are the same.
//
// The file is a header, then entries one after another, each its length,
// its CRC-32 and its bytes; a bad entry ends the read, and the entries
// before it stand.

// logDiskBinary names the code log-v1.bin was written by, as
// requestDiskBinary does requests-v1.bin's: the files a log is read into
// blocks, kept and read back through (logSource).
var logDiskBinary = sync.OnceValue(func() string {
	return sourceKey(logSource, "log")
})

// sourceKey is a hash of salt and src's files, or the binary's own name
// when they can't be read, as it was.
func sourceKey(src embed.FS, salt string) string {
	binary := func() string {
		exe, err := os.Executable()
		if err != nil {
			return ""
		}
		return statKey(exe)
	}
	names, err := fs.Glob(src, "*.go")
	if err != nil || len(names) == 0 {
		return binary()
	}
	h := sha256.New()
	io.WriteString(h, salt)
	for _, name := range names { // in lexical order
		b, err := src.ReadFile(name)
		if err != nil {
			return binary()
		}
		fmt.Fprintf(h, "\x00%s\x00%d\x00", name, len(b))
		h.Write(b)
	}
	return fmt.Sprintf("source %x", h.Sum(nil))
}

//
//go:embed catalog_asks.go client_agents.go ledger.go log_change_darwin.go log_change_linux.go log_change_other.go log_change_windows.go log_disk.go log_file.go log_file_other.go log_index.go probes.go request_disk.go request_disk_map_other.go request_disk_map_unix.go request_page.go request_snapshot.go served.go usage.go
var logSource embed.FS

func appendDiskString(b []byte, s string) []byte {
	b = binary.AppendUvarint(b, uint64(len(s)))
	return append(b, s...)
}

// diskEntry is c as an entry, appended to b[:0], or nil when it can't be
// kept: a chunk of another computer's day, or one whose times are in a
// zone that can't be named again. A write hands each entry the last one's
// b: grown from nil an entry at a time, a first write of 15.7k sessions
// allocated ~300 MB in the seconds after a cold start's first page, and
// the heap grew to 764 MB before a collection, the footprint's peak
// (#2278).
func diskEntry(b []byte, c *rowChunk) []byte {
	archive, locations := c.Archive, c.Locations
	if len(archive) == 0 {
		archive, locations = c.encode(func([]byte) bool { return true })
	}
	b = b[:0]
	put := func(v uint64) { b = binary.AppendUvarint(b, v) }
	put(uint64(c.Count))
	// a chunk without calls has no Latest: the zero time's UnixNano is
	// another time, read back as a call long ago, and such a chunk was
	// settled after a read where it wasn't after a build (heatSplit), so a
	// new version paired its whole history on two starts, not one (#2278)
	latest := int64(0)
	if !c.Latest.IsZero() {
		latest = c.Latest.UnixNano()
	}
	put(uint64(latest))
	put(uint64(len(locations)))
	for _, loc := range locations {
		name, offset := time.Unix(0, 0).In(loc).Zone()
		if loc == time.Local {
			name = "Local"
		} else if loc != time.UTC && loc.String() != name {
			// a zone of the tz database, named by it
			name = "@" + loc.String()
		}
		b = appendDiskString(b, name)
		put(uint64(int64(offset)))
	}
	put(uint64(len(archive)))
	if !readMapped(c.mapped, func() { b = append(b, archive...) }) {
		return nil
	}
	return b
}

var errDiskEntry = errors.New("bad requests entry")

// readDiskEntry is the chunk an entry holds.
func readDiskEntry(b []byte) (*rowChunk, error) {
	take := func() uint64 {
		n, k := binary.Uvarint(b)
		if k <= 0 {
			b = nil
			return 0
		}
		b = b[k:]
		return n
	}
	text := func() (string, bool) {
		n := take()
		if b == nil || n > uint64(len(b)) {
			return "", false
		}
		s := string(b[:n])
		b = b[n:]
		return s, true
	}
	c := &rowChunk{}
	c.Count = int(take())
	if latest := int64(take()); latest != 0 {
		c.Latest = time.Unix(0, latest).In(time.Local)
	}
	n := take()
	if b == nil || n > uint64(len(b)) {
		return nil, errDiskEntry
	}
	for range n {
		name, good := text()
		offset := int(int64(take()))
		if !good || b == nil {
			return nil, errDiskEntry
		}
		var loc *time.Location
		switch {
		case name == "Local":
			loc = time.Local
		case name == "UTC":
			loc = time.UTC
		case len(name) > 0 && name[0] == '@':
			l, err := time.LoadLocation(name[1:])
			if err != nil {
				return nil, err
			}
			loc = l
		default:
			loc = time.FixedZone(name, offset)
		}
		c.Locations = append(c.Locations, loc)
	}
	n = take()
	if b == nil || n != uint64(len(b)) || n == 0 {
		return nil, errDiskEntry
	}
	c.Archive = b
	c.Bytes = int64(len(b) + len(c.Locations)*8)
	return c, nil
}

// diskMapping is the file mapped into memory, where the system can map
// it: the chunks read from it are of its pages, not of the heap. Their
// 41MB of a 421k-call history were a fifth of a warm magpie's heap, and
// the collector let the heap grow by as much again before collecting
// (#3493). It is unmapped once no chunk read from it is left.
type diskMapping struct {
	data []byte
	// spill: a build's own file (archiveSpill), not requests-v1.bin
	spill bool
}

// diskUnmapped, in tests, is told each time a mapping is let go of.
var diskUnmapped atomic.Pointer[func()]

// readMapped runs fn, which reads m's pages (none, with m nil). A fault
// reading them, the file cut short under the mapping by another program,
// is false and not a crash: magpie only ever renames a new file over it.
func readMapped(m *diskMapping, fn func()) (ok bool) {
	if m == nil {
		fn()
		return true
	}
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		if r := recover(); r != nil {
			if _, fault := r.(runtime.Error); !fault {
				panic(r)
			}
			ok = false
		}
	}()
	fn()
	runtime.KeepAlive(m)
	return true
}

func cutDiskEntry(b []byte) (entry, rest []byte, ok bool) {
	n, k := binary.Uvarint(b)
	if k <= 0 || n == 0 || n > 256<<20 || uint64(len(b)-k) < 4+n {
		return nil, nil, false
	}
	sum := binary.LittleEndian.Uint32(b[k:])
	end := k + 4 + int(n)
	entry = b[k+4 : end : end]
	if crc32.ChecksumIEEE(entry) != sum {
		return nil, nil, false
	}
	return entry, b[end:], true
}

func writeDiskEntry(w *bufio.Writer, b []byte) error {
	var head [binary.MaxVarintLen64 + 4]byte
	n := binary.PutUvarint(head[:], uint64(len(b)))
	binary.LittleEndian.PutUint32(head[n:], crc32.ChecksumIEEE(b))
	if _, err := w.Write(head[:n+4]); err != nil {
		return err
	}
	_, err := w.Write(b)
	return err
}
