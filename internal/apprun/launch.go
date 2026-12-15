package apprun

import (
	"os"

	"github.com/yetone/magpie/internal/proc"
)

func launch(exe string, args, env []string) error {
	cmd := proc.Command(exe, args...)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	detach(cmd)
	return proc.StartReaped(cmd)
}

// Respawn lets the Windows WebView retry with a fresh environment.
func Respawn(extra ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return launch(exe, os.Args[1:], append(os.Environ(), extra...))
}
