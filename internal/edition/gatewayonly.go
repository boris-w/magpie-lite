//go:build gatewayonly

package edition

// A constant lets the compiler drop the desktop client integrations,
// artifact servers and update handlers from Lite releases.
const GatewayOnly = true

// UseGatewayOnly is already in effect at build time.
func UseGatewayOnly() {}
