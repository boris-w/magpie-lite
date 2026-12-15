package gateway

import (
	"github.com/yetone/magpie/internal/proc"
	"runtime"
)

// memGOOS and memRoot are the system memLimit reads, and the root its
// files are under, for tests.
var (
	memGOOS = runtime.GOOS
	memRoot = "/"
)

// memOwn says memLimit reads this computer, so where it reads nothing
// the computer's memory may stand in. A test's root is not this computer
// even when it names this computer's system: such a root, holding
// nothing, read the test machine's own memory as its own (#5118, on Linux
// CI and WSL).
func memOwn() bool { return memGOOS == runtime.GOOS && memRoot == "/" }

// memLimit is the memory magpie's processes may use (proc.MemLimitAt).
func memLimit(goos, root string) (int64, string) { return proc.MemLimitAt(goos, root) }
