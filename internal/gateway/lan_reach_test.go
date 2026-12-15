package gateway

import (
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// What is judged: a Remote magpie at a private address or a .local name,
// not through a proxy of its own; never a cloud provider, a public
// address, a name, or this computer.
func TestReachJudgesRemoteMagpiesOnPrivateNetworksAlone(t *testing.T) {
	for _, c := range []struct {
		p    provider.Provider
		want bool
	}{
		{provider.Provider{Preset: provider.RemoteMagpiePreset, Chat: "http://192.168.31.5:3425/v1"}, true},
		{provider.Provider{Preset: provider.RemoteMagpiePreset, Chat: "http://10.0.0.2:3425/v1"}, true},
		{provider.Provider{Preset: provider.RemoteMagpiePreset, Chat: "http://studio.local:3425/v1"}, true},
		{provider.Provider{Preset: provider.RemoteMagpiePreset, Chat: "http://127.0.0.1:3425/v1"}, false},
		{provider.Provider{Preset: provider.RemoteMagpiePreset, Chat: "https://magpie.example.com/v1"}, false},
		{provider.Provider{Preset: provider.RemoteMagpiePreset, Chat: "http://100.101.1.2:3425/v1"}, false},
		{provider.Provider{Preset: provider.RemoteMagpiePreset, Chat: "http://192.168.31.5:3425/v1", Proxy: "socks5://127.0.0.1:1080"}, false},
		{provider.Provider{Chat: "http://192.168.31.5:11434/v1"}, false},
	} {
		if got := reachAddr(c.p) != ""; got != c.want {
			t.Errorf("%s (proxy %q, preset %q): judged %v, want %v", c.p.Chat, c.p.Proxy, c.p.Preset, got, c.want)
		}
	}
}
