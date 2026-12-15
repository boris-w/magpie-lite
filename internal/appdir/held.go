package appdir

// What keeps magpie's folders from moving on Windows (#7812): there a
// folder can't be renamed while any process has a file in it open, and
// one magpie doesn't run often does. An agent keeps the MCP servers it
// started from magpie's mcp-npm folder for its whole session, whether
// magpie quits or not. So a move first checks that the folder can be
// moved at all, before a byte is copied, and names what holds it: the
// user quits those and moves again.

// A Proc is a running process as a listing of every one saw it.
type Proc struct {
	PID, PPID int
	Args      string // its command line
}

// HeldBy lists every running process, where a folder can't be renamed
// while one has a file in it open (Windows); nil elsewhere, where a
// rename never waits on them. The cli sets it (appdir can't import proc).
var HeldBy func() ([]Proc, error)

// checkSuffix names a folder while movable checks it; Unreachable, at
// every start, puts one a magpie that died in the check left back.
const checkSuffix = ".moving-check"
