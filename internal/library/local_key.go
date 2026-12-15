package library

import (
	"errors"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/settings"
)

// SetKeyHere updates local authentication, then refreshes the gateway
// URLs and credentials in managed MCP configurations. Report sync failures
// separately because the local gateway setting has already changed.
func SetKeyHere(on bool) (rekeyed, err error) {
	if on && gateway.LocalKey() == "" {
		return nil, errors.New("magpie couldn't make the key for this computer's apps in its folder")
	}
	if err := settings.SetLocalKey(on); err != nil {
		return nil, err
	}

	results, syncErr := Sync()
	if results != nil {
		for _, p := range results.Problems {
			if mcpProblem(p) {
				syncErr = errors.Join(syncErr, errors.New(p.Error))
			}
		}
	}
	return syncErr, nil

}
