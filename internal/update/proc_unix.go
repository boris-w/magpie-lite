//go:build !windows

package update

import (
	"os/exec"
	"syscall"

	"github.com/yetone/magpie/internal/proc"
)

// detach keeps a relaunched magpie out of this one's process group, so it
// outlives it.
func detach(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
}

// Reexec runs exe in this process's place with args and env: the same
// process, in the same terminal or under the same service manager, now
// running the new version (magpie web's restart to update).
func Reexec(exe string, args, env []string) error {
	proc.EndProbes() // the new version doesn't know them, nor waits on them
	return syscall.Exec(exe, append([]string{exe}, args...), env)
}
