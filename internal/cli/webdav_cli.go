package cli

import (
	"net/url"
)

// WebDAV, S3, GitHub, Azure Blob and Google Drive sync from the terminal: what Settings › Sync does, through
// the same davsync.Configure, Now, Off and Dismiss. One backend is on at a time.

func host(address string) string {
	if u, err := url.Parse(address); err == nil && u.Host != "" {
		return u.Host
	}
	return address
}
