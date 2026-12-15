//go:build windows && !nogui

package gui

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// visibleDesktop says whether this process's window station is one a
// person sees (WSF_VISIBLE): not a service's, nor an SSH session's. True
// when it can't be told, so the question is asked as before.
func visibleDesktop() bool {
	ws, _, _ := procGetWinStation.Call()
	if ws == 0 {
		return true
	}
	// USEROBJECTFLAGS: fInherit, fReserved (BOOLs), dwFlags
	var flags struct{ inherit, reserved, flags uint32 }
	var n uint32
	const uoiFlags, wsfVisible = 1, 1
	ok, _, _ := procGetUserObjInfo.Call(ws, uoiFlags, uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return true
	}
	return flags.flags&wsfVisible != 0
}

var (
	procGetWinStation  = windows.NewLazySystemDLL("user32.dll").NewProc("GetProcessWindowStation")
	procGetUserObjInfo = windows.NewLazySystemDLL("user32.dll").NewProc("GetUserObjectInformationW")
	comctl32           = windows.NewLazySystemDLL("comctl32.dll")
	procTaskDialogIndi = comctl32.NewProc("TaskDialogIndirect")
	procSHCreateItem   = windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName")
)
