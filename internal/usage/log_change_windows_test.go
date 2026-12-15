//go:build windows

package usage

import (
	"os"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Probe the API independently: an implementation returning an empty stamp on
// a supported filesystem must fail, rather than turn the test into a skip.
func requireChangeStamp(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var basic fileBasicInfo
	err = windows.GetFileInformationByHandleEx(windows.Handle(f.Fd()), windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic)))
	if err == windows.ERROR_NOT_SUPPORTED || err == windows.ERROR_INVALID_FUNCTION || err == nil && basic.ChangeTime == 0 {
		t.Skip("filesystem does not expose ChangeTime")
	}
	if err != nil {
		t.Fatal(err)
	}
	info, err := statLogFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stamp := logChangeStamp(info)
	if stamp == "" {
		t.Fatal("ChangeTime is available but the snapshot has no stamp")
	}
	want := time.Unix(basic.ChangeTime/10_000_000-11_644_473_600, basic.ChangeTime%10_000_000*100)
	if got := logChangeTime(info); !got.Equal(want) {
		t.Fatalf("captured ChangeTime %v != FILETIME %v", got, want)
	}
	return stamp
}

func TestWindowsFileBasicInfoLayout(t *testing.T) {
	var basic fileBasicInfo
	if unsafe.Sizeof(basic) != 40 || unsafe.Offsetof(basic.ChangeTime) != 24 || unsafe.Offsetof(basic.FileAttributes) != 32 {
		t.Fatal("FILE_BASIC_INFO ABI mismatch")
	}
}

func TestWindowsChangeTimeFailureUsesFingerprint(t *testing.T) {
	pageHome(t)
	historyLog(t, 3)
	f, err := os.Open(Path())
	if err != nil {
		t.Fatal(err)
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	// A closed handle cannot query FILE_BASIC_INFO, but the saved file identity
	// remains valid. No synthetic or stale change time may be returned.
	got := stampLogHandle(f, info)
	if logChangeStamp(got) != "" || !sameLogFile(got, info) {
		t.Fatal("failed query did not preserve fingerprint fallback")
	}
}

func TestLogChangeStatFileHasStamp(t *testing.T) {
	pageHome(t)
	historyLog(t, 3)
	stamp := requireChangeStamp(t, Path())
	if len(stamp) == 0 {
		t.Fatal("empty stamp")
	}
}

func TestLogChangeSnapshotReuseWithoutFingerprint(t *testing.T) {
	pageHome(t)
	settleLogClock(t)
	historyLog(t, 1034)
	first := readLogSnapshot()
	requireChangeStamp(t, Path())
	// Simulate the no-fingerprint cache-hit path: with a live change-time
	// stamp the snapshot must still be reused even though it has no hash.
	logIndex.Lock()
	logIndex.snapshot.hash = ""
	logIndex.Unlock()
	second := readLogSnapshot()
	if second != first {
		t.Fatal("snapshot rebuilt despite a valid change-time stamp")
	}
	if logChangeStamp(second.info) == "" {
		t.Fatal("reused snapshot lost its stamp")
	}
}
