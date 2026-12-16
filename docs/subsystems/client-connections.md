# Client connections

The [Providers dialog](../../internal/gui/assets/clientconnection.js) offers one model connection per local client. The only targets are Claude Code and Codex. [Configuration fields and precedence](../integrating.md#client-configuration-files) describe the two native formats. The dialog never runs a client or accesses its login store. The API is separate from gateway administration.

## Selection and preview

[connectionRoutes](../../internal/gui/client_connection.go) accepts `list`, `preview` and `apply` on the management page. Browser requests require a local, unforwarded peer. The caller identifies the client, mode, catalog entry and, for a direct connection, an enabled key. File paths, endpoints and credentials come from the host.

[Target selection](../../internal/clientconfig/target.go) limits choices to the client's visible catalog. Direct uses a compatible Messages or Responses endpoint and the upstream model ID. A display alias does not change that ID. Gateway uses a qualified model or group and the local gateway credential. Only masked key labels reach this dialog.

[Plan](../../internal/clientconfig/connection.go) validates the edit in memory with [format-aware helpers](../../internal/edit/preview.go). A process-local revision binds the request, resolved destination, current file and saved record. The UI drops late replies when the selection changes. Opening or canceling the dialog never writes a client setting.

## Apply and restore

[Apply](../../internal/clientconfig/connection.go) takes a per-client file lock and the [Library change lock](../../internal/library/library.go), resolves the selection again and checks the preview revision. It writes a private record at `client-connections/<client>.json` in the Lite configuration directory and updates the client file. [Atomically](../../internal/edit/file.go) rolls back failed replacements. In gateway mode the host resolves the protected local key at apply time.

The record keeps the original [managed fields](../../internal/clientconfig/config.go) across switches, plus a digest of their last applied values. An original field can contain a previous API key. External changes to those fields block further writes. Edits elsewhere, including an added MCP table, survive undo. Restoration removes the record and removes a newly created client file only when no other content remains. A missing provider does not block restoration.

## Verification

The [CI workflow](../../.github/workflows/ci.yml) runs `go test ./internal/clientconfig` with synthetic homes on Linux and macOS. [Local access tests](../../internal/gui/client_connection_test.go) cover the management boundary. The [browser suite](../../internal/gui/tests/lite.test.cjs) exercises the packaged UI in both engines, checks native client files and contacts a loopback fixture with the gateway stopped.
