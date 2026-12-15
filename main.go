// Magpie Lite runs Magpie as an AI gateway. The commands live in
// internal/cli; this is only where the binary starts.
package main

import (
	_ "embed"

	"github.com/yetone/magpie/internal/budget"
	"github.com/yetone/magpie/internal/cli"
	"github.com/yetone/magpie/internal/gwbudget"
	"github.com/yetone/magpie/internal/gwmw"
	"github.com/yetone/magpie/internal/masking"
	"github.com/yetone/magpie/internal/notices"
	"github.com/yetone/magpie/internal/routes"
)

// version is set at build time: -ldflags "-X main.version=…" (Makefile,
// Dockerfile, magpie-releases), so it stays in package main.
var version = "dev"

// the notices of what is compiled into every build (moejs's Intl data and
// code), carried by the binary itself, since most release assets are a
// bare binary
//
//go:embed THIRD_PARTY_NOTICES
var thirdParty string

func main() {
	notices.Text = thirdParty
	// These gateway services are always part of Lite. Key limits and
	// masking still use the policies chosen for each request.
	gwbudget.Limit(budget.Limiter{})
	gwmw.Mask(masking.Masker{})
	for name, strategy := range routes.Builtin {
		routes.Register(name, strategy)
	}
	cli.Main(version)
}
