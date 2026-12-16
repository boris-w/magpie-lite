# Desktop and web UI

**Providers → Connect client** and the provider row menu open the [connection dialog](../../internal/gui/assets/clientconnection.js) on demand. This uses the existing editor, menus and confirmation lifecycle. The empty provider page also offers restoration. Client edits go through the [local management handler](../../internal/gui/client_connection.go). See [client connections](client-connections.md) for the preview and write boundary.

The [desktop entry point](../../internal/gui/app.go) creates the Wails host. The [web entry point](../../internal/cli/web_cli.go) opens a management listener, by default on `127.0.0.1:3430`. The [web server](../../internal/gui/web.go) accepts the login link printed for that instance. Keep that link private. The gateway runs on a separate listener by default.

Both entry points use [Handler](../../internal/gui/api.go) and the same [HTML](../../internal/gui/assets/index.html), [styles](../../internal/gui/assets/app.css) and [JavaScript](../../internal/gui/assets/app.js). The navigation includes Library, Providers, Routing, Routing groups, Gateway and Usage. Library has two pages. Settings remains accessible separately. Removed tabs have no corresponding handlers. A stale browser link returns to Providers.

The tray panel shows usage and routing, plus allowances when a provider has them. It restores a saved tab when available, falling back to usage for an older tab or an empty allowances list. Its [sizing tests](../../internal/gui/tests/panel-fit-tabs.test.cjs) cover the current tab and delayed replies.

The desktop window honors the tray preference on a plain launch. The [lightweight window code](../../internal/gui/lightweight.go) coalesces repeated opens during creation. [Restart](../../internal/gui/restart.go) reopens the installed application or relaunches the web server with the current arguments. The [process helpers](../../internal/apprun) locate the running executable. Application upgrades require installing a release.

The [Makefile](../../Makefile) packs the original assets for distribution. Linux archives use the web interface and CLI without a native window. macOS and Windows archives include the desktop app. [Packaging](../../build/ci/package.sh) verifies each archive on GitHub-hosted runners. [Browser tests](../../internal/gui/tests/README.md) exercise the web path and [desktop tests](../../internal/gui/plain_open_test.go) cover startup preferences.
