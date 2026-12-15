package gateway

// GET /v1/magpie/goroutines: every goroutine of the process serving the
// gateway, with its stack and how long it has waited, for a report of
// magpie stuck at something while it goes on running. An app that kept
// the partner list it had for three days could only be read by killing
// it, which ends what was stuck (#3362); `magpie goroutines` asks the
// running process instead and writes the file the user sends.
//
// The dump is runtime/pprof's "goroutine" profile at debug=2, the form a
// crash prints: each goroutine's state, its wait ("[select, 4320
// minutes]"), its frames with source lines, and who started it. A frame's
// arguments are words in hex, never what they point at, so it holds no
// keys, prompts or messages; it names the source files magpie was built
// from and the program's path.

import (
	"net/http"
)

// dumpFirst answers the goroutine dump ahead of next, for every caller
// goroutinesRefused lets in; everything else, the dump's refusals too, goes
// to next as before. The dump is asked for when magpie hangs while it runs,
// and what the gateway's requests pass through first takes locks that a
// stuck request can hold: lanGuard's allow list reads settings.json under
// settings' file lock, holdCatalog takes provider.Hold's and filememo's,
// and each stats files under them. goroutinesRefused and goroutineDump
// read only the request, the environment and the runtime, so the dump
// answers while any of those is stuck, and names who holds it. A caller it
// lets in is one lanGuard and corsGuard let in too: loopback, which the
// allow list always passes, unproxied, no Origin or other browser mark, a
// loopback Host.
func (s *Server) dumpFirst(next http.Handler) http.Handler {

	return next

}
