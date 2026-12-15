package provider

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// bytesPerCall is what f allocates a call, over n calls.
func bytesPerCall(n int, f func()) uint64 {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	for range n {
		f()
	}
	runtime.ReadMemStats(&b)
	return (b.TotalAlloc - a.TotalAlloc) / uint64(n)
}

// fileHolds compares a file with what would be written a piece at a
// time: the same bytes hold, a byte off anywhere doesn't, and a check
// allocates far less than the file.
func TestFileHoldsPieceAtATime(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []int{0, 1, 32<<10 - 1, 32 << 10, 32<<10 + 1, 500 << 10} {
		b := bytes.Repeat([]byte("0123456789abcdef"), n/16+1)[:n]
		path := filepath.Join(dir, "f")
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if !fileHolds(path, b, 0o600) {
			t.Fatalf("%d bytes: the same bytes don't hold", n)
		}
		for _, at := range []int{0, n / 2, n - 1} {
			if n == 0 {
				break
			}
			c := bytes.Clone(b)
			c[at] ^= 1
			if fileHolds(path, c, 0o600) {
				t.Fatalf("%d bytes: a byte off at %d holds", n, at)
			}
		}
		if n > 0 && fileHolds(path, b[:n-1], 0o600) {
			t.Fatalf("%d bytes: a shorter file holds", n)
		}
		if n == 500<<10 {
			if got := bytesPerCall(20, func() { fileHolds(path, b, 0o600) }); got > 16<<10 {
				t.Fatalf("a check of %d bytes allocated %d", n, got)
			}
		}
	}
}
