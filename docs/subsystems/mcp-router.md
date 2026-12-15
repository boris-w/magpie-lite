# MCP router

The Library can write a server directly into a selected client's configuration. With the router enabled, compatible clients can instead receive a shared HTTP entry. [SetMCPHub and ServerHub](../../internal/library/mcp_hub.go) control the global switch and per-server exceptions. A server marked direct keeps its own entry. A client connecting from another machine uses the supplied router address and receives no local file writes.

[Gateway MCP handling](../../internal/gateway/hub_mcp.go) lists tools and forwards calls according to the caller's assignments. The Library connects to configured remote endpoints or starts configured stdio commands. A command can run when the user checks a server or requests its tools. Idle processes can stop and restart on demand. Use a direct entry for a command that needs the client's project working directory. The [server checks](../../internal/library/mcp_check.go) report connection and startup failures.

Use `magpie library mcp router on` or `off` to change the shared router. Set an individual server with `magpie library mcp router <name> shared` or `direct`. Reconciliation rewrites affected client entries. Server settings remain available after disabling a server.

[End-to-end coverage](../../internal/gui/tests/lite.test.cjs) creates a server through the editor, checks a client file, calls a loopback tool through the router and checks the recorded usage. The same fixture checks toggling the optional code tool and removing the server. [Router UI tests](../../internal/gui/tests/library-mcp-hub.test.cjs) exercise assignments and addresses.
