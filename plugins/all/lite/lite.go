// Package lite gathers the built-in plugins used by Magpie Lite.
// Keep the upstream catalog in plugins/all available for the full suite.
package lite

import (
	_ "github.com/yetone/magpie/plugins/budget"
	_ "github.com/yetone/magpie/plugins/gateway"
	_ "github.com/yetone/magpie/plugins/groups"
	_ "github.com/yetone/magpie/plugins/middleware"
	_ "github.com/yetone/magpie/plugins/redact"
	_ "github.com/yetone/magpie/plugins/rotation"
	_ "github.com/yetone/magpie/plugins/routing"
	_ "github.com/yetone/magpie/plugins/usage"
)
