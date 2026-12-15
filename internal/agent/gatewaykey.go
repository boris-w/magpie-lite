package agent

import (
	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/gateway"
)

func keyAt(gw string) string {
	if onAnotherMachine(gw) {
		if k := access.LANSecret(); k != "" {
			return k
		}
		return gateway.Token
	}
	return gateway.OwnKey()
}

// KeyAt is keyAt, for what else magpie gives an agent that reaches the
// gateway at gw (the library's MCP servers relayed through it).
func KeyAt(gw string) string { return keyAt(gw) }
