// Package autostart opens magpie when the user logs in, in the tray with
// no window, so the gateway every agent is pointed at is there from the
// start. Whether it does is the system's own record — a launch agent on
// the Mac, a Run value on Windows, an autostart entry on Linux — not a
// setting of magpie's, so it can't say one thing while the system does
// another.
package autostart

// LoginItemsURL opens System Settings' Login Items pane, where a record
// that NeedsAllowing is allowed again.
const LoginItemsURL = "x-apple.systempreferences:com.apple.LoginItems-Settings.extension"
