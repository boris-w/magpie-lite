// Package wslrun runs, from magpie on Windows, a command that is installed
// only in a WSL distro: Claude Code signed in to inside Ubuntu, say. The
// command is found in a distro that is running (a stopped one is never
// started to look), and run there through wsl.exe, in the distro's own
// home and login, with what magpie hands it (its config directory, the
// files it writes, its own executable for a helper) told by their paths
// inside the distro.
package wslrun

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

// Nets are the networks Windows has an address on that WSL distros reach
// it through: the IPv4 addresses of its vEthernet (WSL…) adapters (NAT's
// "vEthernet (WSL)" or "vEthernet (WSL (Hyper-V firewall))", a bridged
// switch's "vEthernet (WSL_Bridge_Switch)"), there while WSL's VM runs.
// None off Windows. A var for the tests.
//
// Read at most once a second (netsFresh): the gateway asks it on each
// request from an address that isn't loopback, and each read listed every
// adapter Windows has, with its addresses, again.
var Nets = freshNets

// netsFresh is how long a read of the WSL networks answers for: one an
// adapter gains or loses, as WSL's VM starts or stops, is seen within it.
const netsFresh = time.Second

var (
	readNets  = nets // the tests count the reads
	netsClock = time.Now
	netsRead  struct {
		sync.Mutex
		at  time.Time
		out []*net.IPNet
	}
)

// freshNets is nets as read at most netsFresh ago. The slice and its
// networks are shared, never written.
func freshNets() []*net.IPNet {
	netsRead.Lock()
	defer netsRead.Unlock()
	now := netsClock()
	if at := netsRead.at; !at.IsZero() && !now.Before(at) && now.Sub(at) < netsFresh {
		return netsRead.out
	}
	netsRead.at, netsRead.out = now, slices.Clip(readNets())
	return netsRead.out
}

func nets() []*net.IPNet {
	if runtime.GOOS != "windows" {
		return nil
	}
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []*net.IPNet
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || !strings.Contains(i.Name, "(WSL") {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLinkLocalUnicast() {
				out = append(out, n)
			}
		}
	}
	return out
}

// Via are Windows' own addresses off the WSL networks that a distro under
// NAT reaches Windows at instead of its address on vEthernet (WSL), where a
// firewall keeps WSL off that one (agent.wslFindVia, gateway.WSLVia), and
// those being tried for it (listened at while a distro is asked, never
// written into an agent): kept in magpie's folder (wsl-via), one a line,
// a tried one after "try ", read again after viaAge. A file that can't be
// read keeps the last read.
func Via() (via, trying []net.IP) {
	path := viaPath()
	viaState.Lock()
	defer viaState.Unlock()
	if viaState.path == path && time.Since(viaState.at) < viaAge {
		return viaState.ips, viaState.trying
	}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return viaState.ips, viaState.trying
	}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		to := &via
		if t, ok := strings.CutPrefix(l, "try "); ok {
			l, to = strings.TrimSpace(t), &trying
		}
		if ip := net.ParseIP(l); viaOK(ip) && !slices.ContainsFunc(*to, ip.Equal) {
			*to = append(*to, ip)
		}
	}
	viaState.ips, viaState.trying, viaState.at, viaState.path = via, trying, time.Now(), path
	return via, trying
}

var viaState struct {
	sync.Mutex
	ips, trying []net.IP
	at          time.Time
	path        string
}

const viaAge = 10 * time.Second

func viaPath() string { return filepath.Join(settings.Dir(), "wsl-via") }

func viaOK(ip net.IP) bool { return ip != nil && !ip.IsUnspecified() }
