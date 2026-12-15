// Package claudelock takes the mkdir locks Claude Code holds while it
// saves its files, taken as Claude Code takes them (2.1.316, its bundled
// proper-lockfile): a lock is a directory made with mkdir, held while it
// stands and let go by removing it. Its holder touches it every few
// seconds; one not touched for longer than the lock's stale time is left
// by a holder that died, and is taken over.
package claudelock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var (
	// Wait is how long a caller waits for Claude Code to let a lock go.
	Wait = 20 * time.Second
	// poll is how often a held lock is looked at again.
	poll = 100 * time.Millisecond
	// Keep the lock alive while writing the MCP configuration.
	touch = 2 * time.Second
)

// A lock protecting ~/.claude.json may go this long without a heartbeat.
const configStale = 10 * time.Second

// ErrHeld is a lock Claude Code held past Wait.
var ErrHeld = errors.New("Claude Code is saving its settings: try again in a moment")

// Config takes the lock Claude Code saves the config file path under: at
// the file's real path (proper-lockfile resolves it) plus ".lock". A
// file whose folder isn't there yet (Claude Code never run) has no lock
// to wait for.
func Config(path string) (release func(), err error) {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		path = r
	}
	if fi, err := os.Stat(filepath.Dir(path)); err != nil || !fi.IsDir() {
		return func() {}, nil
	}
	path += ".lock"
	deadline := time.Now().Add(Wait)
	for {
		err := os.Mkdir(path, 0o755)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			return nil, fmt.Errorf("take Claude Code's lock %s: %w", path, err)
		}
		if fi, serr := os.Stat(path); serr == nil && time.Since(fi.ModTime()) > configStale {
			// its holder died without letting it go: Claude Code takes
			// such a lock over the same way
			if os.Remove(path) == nil {
				continue
			}
		}
		if time.Now().After(deadline) {
			return nil, ErrHeld
		}
		time.Sleep(poll)
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(touch)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				now := time.Now()
				_ = os.Chtimes(path, now, now)
			}
		}
	}()
	return func() {
		close(stop)
		<-done
		_ = os.Remove(path)
	}, nil
}
