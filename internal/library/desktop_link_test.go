package library

import (
	"os/exec"
)

// cmdExe is found before a test's sandbox takes PATH away.
var cmdExe, _ = exec.LookPath("cmd")
