package apprun

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"

	"github.com/yetone/magpie/internal/proc"
)

// ErrCanceled is the administrator's password prompt dismissed.
var ErrCanceled = errors.New("the administrator prompt was canceled")

// run runs a command as administrator; a test stands in for it.
var run = func(name string, args ...string) ([]byte, error) {
	return proc.Command(name, args...).CombinedOutput()
}

// AsAdmin runs a shell script as root, after the system's password prompt,
// which says why (on a Mac). ErrCanceled is the prompt dismissed.
func AsAdmin(why, script string) error {
	var out []byte
	var err error
	switch runtime.GOOS {
	case "darwin":
		out, err = run("osascript", "-e", `do shell script "`+appleString(script)+`" with prompt "`+appleString(why)+`" with administrator privileges`)
		if err != nil && strings.Contains(string(out), "(-128)") {
			return ErrCanceled
		}
	case "linux":
		out, err = run("pkexec", "/bin/sh", "-c", script)
		if code, ok := err.(*exec.ExitError); ok && (code.ExitCode() == 126 || code.ExitCode() == 127) {
			return ErrCanceled // not authorised, or the dialog closed
		}
	default:
		return errors.New("cannot ask for the administrator's password here")
	}
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return errors.New(msg)
		}
	}
	return err
}

// ShellQuote quotes s for /bin/sh.
func ShellQuote(s string) string { return shellQuote(s) }

// shellQuote quotes s for /bin/sh.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// appleString escapes s for an AppleScript string literal.
func appleString(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}

// CanElevate reports whether this system can ask for the administrator's
// password: always on a Mac, with polkit on Linux, not on Windows.
func CanElevate() bool {
	switch runtime.GOOS {
	case "darwin":
		return true
	case "linux":
		_, err := exec.LookPath("pkexec")
		return err == nil
	}
	return false
}
