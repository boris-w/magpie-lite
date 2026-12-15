//go:build !gatewayonly

// Package edition describes the application that assembled Magpie's services.
package edition

// GatewayOnly is set once by the Lite executable, before the first command.
// Gateway clients still have names and routing rules. Their installations,
// configuration files and conversations belong to the clients themselves.
var GatewayOnly bool

// UseGatewayOnly selects the same behavior in a plain go build as the
// gatewayonly build tag selects at compile time in packaged builds.
func UseGatewayOnly() { GatewayOnly = true }
