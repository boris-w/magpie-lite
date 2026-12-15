//go:build !windows && !linux

package gui

// keepWebData: the Mac's webview keeps its data by the bundle id.
func keepWebData() {}
