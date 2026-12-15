package gui

import (
	"sync/atomic"
)

// A magpie of another version keeping the gateway's port sends every
// agent's request its own way, while this one writes the agents' settings
// (matrix0487 on Discord: the app wrote pi a model its older gateway
// didn't know, and pi said 404 "add a provider in magpie first"). Before,
// this magpie only logged it and waited for that one to quit, and only
// the Gateway page said so. Now:
//
//   - an older copy of the app (it says it serves as "app" or "tray", a
//     released version both) is this app's own predecessor: this one
//     takes the gateway over from it once it has no request in flight
//     (gateway.ServedBusy), quitting it as the Gateway page's button does
//     (quitMagpieOnPort: only a magpie of this user's, by its program),
//     so no request is cut off; looked at again every gatewayWatch;
//   - any other (magpie serve, a service, magpie web, a TUI, a newer
//     magpie, a build of its own) is someone's to quit or update: it is
//     left running and the Agents page says so, with what to do
//     (gatewayOther, in /api/state).

// gatewaySkew is a magpie of another version serving the gateway, as the
// page is told it.
type gatewaySkew struct {
	Version string `json:"version"` // the other's
	Mine    string `json:"mine"`    // this magpie's
	Serves  string `json:"serves,omitempty"`
	Pid     int    `json:"pid,omitempty"`
	// Older: it is older than this one; Newer: newer; neither, a build
	// the two can't be ordered by (one of its own)
	Older bool `json:"older,omitempty"`
	Newer bool `json:"newer,omitempty"`
	// Replacing: this app takes the gateway over from it once it is idle;
	// Busy is what it has in flight meanwhile, -1 when it doesn't say
	Replacing bool `json:"replacing,omitempty"`
	Busy      int  `json:"busy,omitempty"`
	// Stuck: why quitting it didn't go (gatewayFixJSON's Reason); this
	// one stops trying, and the page offers the button instead
	Stuck string `json:"stuck,omitempty"`
}

// gatewayOther is the magpie of another version serving the gateway, nil
// while none does (this one serves it, or one of the same version).
var gatewayOther atomic.Pointer[gatewaySkew]

// The background service (`magpie daemon`) of this install, left on the
// version before an app update (Norethcy on X): the link ~/.local/bin/magpie
// follows the app's binary, but the service runs the old one until it
// restarts itself, which it does only once the gateway is idle, and the
// user ran `magpie daemon restart` by hand. The app now asks it, as
// `magpie update` does (gateway.RestartPath): it restarts into the new
// version once idle, in the same place under the system's service manager,
// and the page says nothing is wrong while it comes up (PortHeld.Own).
