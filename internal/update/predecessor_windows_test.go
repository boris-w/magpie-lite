package update

import (
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// The magpie before is gone but its WebView2 isn't yet: the start waits
// for the msedgewebview2 processes it left (vsoullai on X, 0.1.4096: the
// new magpie's WebView2 joined the old browser going down and hung). The
// old magpie here is this test binary; its "WebView2" is a copy of it named
// msedgewebview2.exe that ends 3s after it.
const testPredecessorEnv = "MAGPIE_TEST_PREDECESSOR"

func init() {
	v := os.Getenv(testPredecessorEnv)
	if v == "" {
		return
	}
	role, arg, _ := strings.Cut(v, ",")
	switch role {
	case "old": // arg: the web copy, then its done file
		exe, done, _ := strings.Cut(arg, ",")
		web := exec.Command(exe, "-test.run=^$")
		web.Env = append(os.Environ(), testPredecessorEnv+"=web,"+done)
		if err := web.Start(); err != nil {
			os.Exit(2)
		}
		os.Stdout.WriteString("ready\n")
		io.Copy(io.Discard, os.Stdin) // the test lets it go
		os.Exit(0)
	case "stuck": // quits into a DLL detach that never returns
		runtime.LockOSThread()
		k := windows.NewLazySystemDLL("kernel32.dll")
		sleep := k.NewProc("Sleep")
		if sleep.Find() != nil {
			os.Exit(9)
		}
		// a fiber-local storage callback runs on ExitProcess's last thread:
		// Sleep(INFINITE)
		idx, _, _ := k.NewProc("FlsAlloc").Call(sleep.Addr())
		if idx == 0xFFFFFFFF {
			os.Exit(9)
		}
		if ok, _, _ := k.NewProc("FlsSetValue").Call(idx, 0xFFFFFFFF); ok == 0 {
			os.Exit(9)
		}
		os.Exit(0)
	case "web": // arg: the file it writes as it ends
		time.Sleep(3 * time.Second)
		os.WriteFile(arg, []byte("done"), 0o644)
		os.Exit(0)
	}
}
