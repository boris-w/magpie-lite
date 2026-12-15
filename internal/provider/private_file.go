package provider

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/filememo"
	"github.com/yetone/magpie/internal/steady"
)

// writePrivate replaces a file readable by the user alone, atomically, so
// an agent reading it at that moment sees either version, never half; the
// new one is on the disk before it is renamed over the old (#1505).
func writePrivate(path string, b []byte) error {
	if fileHolds(path, b, 0o600) { // the file has these bytes (#6289): nothing moves
		return nil
	}
	defer filememo.Forget() // read again, where a request holds it
	return writePrivateQuiet(path, b)
}

// writePrivateQuiet is writePrivate with nothing read forgotten: a
// request holding the file reads the old bytes for up to a second.
func writePrivateQuiet(path string, b []byte) error {
	if fileHolds(path, b, 0o600) {
		return nil
	}
	path, err := edit.Target(path) // a symlink stays, its target written
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return steady.WriteFile(path, b, 0o600)
}

func fileHolds(path string, b []byte, perm os.FileMode) bool {
	path, err := edit.Target(path)
	if err != nil {
		return false
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() != int64(len(b)) {
		return false
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != perm {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	// compared a piece at a time: reading the whole file to compare it
	// made a copy of it on every write that found nothing to write, the
	// quota history's ~500 KB once a minute, 1.5 GB of a live magpie's
	// 111 GB in 10 hours
	buf := pieceBuf.Get().(*[32 << 10]byte)
	defer pieceBuf.Put(buf)
	for rest := b; ; {
		n, err := f.Read(buf[:])
		if n > len(rest) || !bytes.Equal(buf[:n], rest[:n]) {
			return false
		}
		rest = rest[n:]
		switch {
		case err == io.EOF:
			return len(rest) == 0
		case err != nil:
			return false
		}
	}
}

// fileHolds reports whether path is a file of exactly b, with the mode
// the write would give it. A read that fails is "no": it is written.
// writeChanged is steady.WriteFile for a file that is left alone, mtime
// and all, when it already holds b (#6289).
func writeChanged(path string, b []byte, perm os.FileMode) error {
	if fileHolds(path, b, perm) {
		return nil
	}
	return steady.WriteFile(path, b, perm)
}

// pieceBuf is a file read a piece at a time.
var pieceBuf = sync.Pool{New: func() any { return new([32 << 10]byte) }}
