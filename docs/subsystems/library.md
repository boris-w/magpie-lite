# Library

[Client connections](client-connections.md) use the Library's change lock when updating the same client files. Model fields have a separate undo record. A later MCP or permission edit survives a switch or restore. Library sync does not configure a model connection.

[Library](../../internal/library/library.go) owns the MCP servers, skills, projects and assignments recorded in `library.json`. It keeps local skill files in the `library` directory under the Lite configuration directory. [Client definitions](../../internal/agent/library_clients.go) supply paths and names for [targets](../../internal/library/targets.go). The Library reads supported configurations and directories to display existing entries and detect conflicts.

The [Library UI](../../internal/gui/assets/plugins/library/client.js) has MCP servers and Skills. [libraryRoutes](../../internal/gui/library.go) handles management requests. A quick view can appear while the full view scans skills. An MCP-only response can refresh that part without rescanning all skill folders. The [CLI](../../internal/cli/library_cli.go) calls the same Library implementation.

Saving assignments and `magpie library sync` reconcile the selected clients' files using [sync.go](../../internal/library/sync.go) and the [editing helpers](../../internal/edit). Unrelated entries stay in place. [Local backups](../../internal/library/backup.go) preserve prior files for managed edits. A failed write is reported for its target. Check the remaining problems before retrying a sync. Project assignments use the chosen project directory.

Changing the [MCP router](mcp-router.md) or [skill router](skill-router.md) can also update the corresponding client files. No application-wide cloud sync service is involved.

[Integration coverage](../../internal/gui/tests/lite.test.cjs) creates a temporary client with an unrelated MCP entry, changes assignments and verifies that the original entry survives removal. [Library tests](../../internal/library) cover the format-specific editors and conflict handling.
