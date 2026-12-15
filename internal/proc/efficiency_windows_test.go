package proc

import (
	"testing"
	"unsafe"
)

func TestPowerNowMatchesSystemPowerStatus(t *testing.T) {
	var raw systemPowerStatus
	r, _, err := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&raw)))
	if r == 0 {
		t.Fatalf("GetSystemPowerStatus failed: %v", err)
	}
	want := powerFromWindowsStatus(raw.ACLineStatus, raw.SystemStatusFlag, true)
	got := PowerNow()
	// Allow only for an actual plug/saver flip mid-call by re-reading once on mismatch.
	if got != want {
		r2, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&raw)))
		want2 := powerFromWindowsStatus(raw.ACLineStatus, raw.SystemStatusFlag, r2 != 0)
		if got != want2 {
			t.Fatalf("PowerNow() = %+v, want %+v (or %+v)", got, want, want2)
		}
	}
}
