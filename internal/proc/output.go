package proc

import (
	"os/exec"
	"time"
)

// OutputGrace is how long the readers of a command that has ended have to
// read what it wrote last, before its Output is closed under them.
var OutputGrace = 2 * time.Second

// StartReaped starts cmd, which magpie leaves running (it outlives magpie
// or ends on its own), and waits for it in the background, so it is
// reaped whenever it ends. Process.Release doesn't reap on Unix: a child
// released and ended stays <defunct> until magpie quits.
func StartReaped(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	ClearProcessEfficiencyMode(cmd.Process.Pid)
	go cmd.Wait()
	return nil
}
