package gateway

// GET /v1/magpie/heap: a Go heap profile of the process serving the
// gateway, for a report of magpie holding too much memory. A macOS
// `sample` of the app names none of Go's frames, so this is the one way
// to see what the Go side holds; `magpie heap` asks for it and writes the
// file the user sends.

import (
	"net/http"
)

// profileRefused is heapRefused for any profile of this process (cpuRefused
// too): what names the profile, cmd the command that asks for it.
func profileRefused(r *http.Request, what, cmd string) string {
	switch {
	case !local(r):
		return "magpie hands its " + what + " only to a program on this computer, over loopback: run " + cmd + " there"
	case fromBrowser(r):
		return "magpie doesn't hand its " + what + " to a web page: run " + cmd + " in a terminal"
	case !loopbackHost(r.Host):
		return "magpie hands its " + what + " only to a call to localhost or a loopback address, not " + r.Host + ": run " + cmd
	}
	return ""
}
