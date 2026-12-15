//go:build unix

package usage

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"
)

// A file cut short under its mapping by another program is a read that
// failed, not a crash.
func TestRequestDiskMappingCutShort(t *testing.T) {
	path := filepath.Join(t.TempDir(), "requests-v1.bin")
	if err := os.WriteFile(path, make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	m, ok := mapDiskFile(path)
	if !ok {
		t.Fatal("not mapped")
	}
	var last byte
	if !readMapped(m, func() { last = m.data[len(m.data)-1] }) || last != 0 {
		t.Fatal("a whole file's read failed")
	}
	if err := os.Truncate(path, 0); err != nil {
		t.Fatal(err)
	}
	if readMapped(m, func() { last = m.data[len(m.data)-1] }) {
		t.Fatal("a read past the cut passed")
	}
	runtime.KeepAlive(m)
}

// The log's full blocks a start reads from log-v1.bin are of the file's
// pages too, not of the heap (#2278).
func TestLogDiskBlocksMapped(t *testing.T) {
	pageHome(t)
	settleLogClock(t)
	t.Cleanup(restartLog)
	restartLog()
	logLines(t, 0, 2*logBlockRows+300)
	readLogSnapshot()
	if _, err := os.Stat(logDiskPath()); err != nil {
		t.Fatalf("the full blocks weren't kept: %v", err)
	}
	restartLog()
	s := readLogSnapshot()
	if len(s.blocks) < 2 {
		t.Fatalf("%d blocks", len(s.blocks))
	}
	for i, c := range s.blocks[:2] {
		if c.mapped == nil {
			t.Fatalf("block %d: read from the file into the heap", i)
		}
		at, start := uintptr(unsafe.Pointer(unsafe.SliceData(c.Archive))), uintptr(unsafe.Pointer(unsafe.SliceData(c.mapped.data)))
		if at < start || at+uintptr(len(c.Archive)) > start+uintptr(len(c.mapped.data)) {
			t.Fatalf("block %d: archive outside the mapping", i)
		}
	}
}
