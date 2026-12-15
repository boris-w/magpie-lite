//go:build !darwin || !cgo

package proc

// Responsible is the process macOS holds responsible for pid, 0 when that
// can't be told (here, always).
func Responsible(pid int) int { return 0 }
