package cli

import (
	"os"
	"syscall"

	"github.com/charmbracelet/lipgloss"
)

// The desktop build is linked as a GUI program so double-clicking it opens
// no console window; such a program starts with no standard streams. When it
// is run from a terminal with a command, borrow that terminal's console so
// `magpie ls` and friends still print. Output that is redirected already has
// somewhere to go and is left alone.
func init() {
	if len(os.Args) < 2 {
		return
	}
	attach := syscall.NewLazyDLL("kernel32.dll").NewProc("AttachConsole")
	const attachParentProcess = ^uintptr(0) // (DWORD)-1
	if t, err := syscall.GetFileType(syscall.Stdout); err == nil && t != 0 {
		return // FILE_TYPE_UNKNOWN is 0: nothing attached
	}
	if r, _, _ := attach.Call(attachParentProcess); r == 0 {
		return
	}
	if out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		os.Stdout, os.Stderr = out, out
		pointStyles(out)
	}
	if in, err := os.OpenFile("CONIN$", os.O_RDWR, 0); err == nil {
		os.Stdin = in
	}
}

// pointStyles points lipgloss at out: its default renderer was made over
// the os.Stdout before this, a handle that was no terminal then, so every
// style would print without colour. The styles made at package init hold
// that renderer, so it is pointed at the console in place. Anything else
// that reads or writes the standard streams takes os.Stdin, os.Stdout or
// os.Stderr when it runs, never in a package variable.
func pointStyles(out *os.File) {
	lipgloss.DefaultRenderer().SetOutput(lipgloss.NewRenderer(out).Output())
}
