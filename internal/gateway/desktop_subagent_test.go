package gateway

import (
	"sync"
)

// desktopSubagentUpstream records only message and count requests. Its
// lock also covers reads, since a fake's handlers run on other goroutines.
type desktopSubagentUpstream struct {
	mu          sync.Mutex
	model, path string
}

func (u *desktopSubagentUpstream) seen() (string, string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.model, u.path
}
