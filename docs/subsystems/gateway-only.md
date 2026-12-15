# Gateway-only build

Magpie Lite starts from [upstream e5173824](https://github.com/yetone/magpie/tree/e5173824876368137be55ab96c36dd1e84ba25d5). The fork keeps the source tree, the Go module path, the native window and tray, the HTML and styles, the model catalog and the gateway engine. The other design references describe upstream features. This page records which ones the Lite executable runs.

## Startup and storage

- [main.go](../../main.go) selects the [gateway built-ins](../../plugins/all/lite/lite.go) and calls `edition.UseGatewayOnly` before `cli.Main`. A plain `go build` selects Lite at entry. The [Makefile](../../Makefile) and [Dockerfile](../../Dockerfile) additionally set the `gatewayonly` build tag so the compiler can remove unreachable code. There is no preference for switching back to the full application.
- [appdir](../../internal/appdir/appdir.go) uses `magpie-lite` for the installed configuration, cache and logs. The upstream portable `data` convention still applies. The gateway keeps its original ports and API formats. Another installation on the same port is left running. Use a separate port to run both.
- [cli.run](../../internal/cli/main.go) rejects commands outside the gateway list before looking for installed clients. The desktop app opens the original window. The headless binary starts the original browser UI. `serve` runs the gateway alone unless `--web` is given.
- [settings.AccountDiscoveryOff](../../internal/settings/accounts.go) and `KeychainOff` stay true in Lite. The gateway uses explicitly configured providers. [Gateway mode](../../internal/gui/gatewaymode.go) keeps client transcripts out of Usage even with earlier session consent. The Usage page omits local subscription actions and check-ins. Account sign-in, background renewal, client configuration changes, subscription bridges, automatic updates and cloud sync are outside this build. An Anthropic API provider still works through `/v1/messages`.

## Interface and request path

[gui.Handler](../../internal/gui/api.go) supplies `gatewayOnly` and Magpie's gateway mode in `boot.js` for both hosts. The [existing shell](../../internal/gui/assets/app.js) opens Providers and uses the existing feature checks for navigation and Settings. A link to a removed page returns to Providers. The tray opens Usage. The [asset packer](../../build/assetpack/main.go) and the page handler share [the same exclusions](../../internal/edition/assets.go). The original HTML, styles, icons and translations are retained.

Clients send requests to [gateway.Server](../../internal/gateway/gateway.go). Its existing provider selection, group routing, failover, protocol conversion, streaming, key limits, masking and usage accounting remain in place. The app omits agent, plugin, library, session and update management routes. The gateway omits the standalone chat demo, MCP and artifact servers and the client subscription callbacks.

## Verification

Run the upstream package suite with `go test -tags nogui ./...` in an isolated test environment. The targeted checks below exercise the compiled edition, including the packed files, disabled routes and client account isolation. They need Go, Node.js and Playwright with Chromium and WebKit.

```sh
make build-release
go test -tags 'nogui gatewayonly packedassets' -run '^Test(GatewayOnly|Packed)' ./internal/cli ./internal/gui ./internal/gateway ./plugins/all/lite
MAGPIE_LITE_BIN="$PWD/magpie" node --test internal/gui/tests/gateway-only.test.cjs
```

The browser test creates a disposable home, an HTTP provider on loopback, one routing group and a second provider through the original editor. It reloads the page, checks the saved provider, exercises direct and streaming group requests and checks the remaining pages. Set `LANGS=zh,en` or `BROWSER=webkit` for a shorter run. Set `ARTIFACT_DIR` to collect screenshots with synthetic data.
