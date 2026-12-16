# Subsystem design references

These pages describe current responsibilities, runtime paths, state, and contracts. Start with the subsystem relevant to your task, then follow its source links to verify the implementation you change.

| Subsystem | Reference |
| --- | --- |
| Application startup, original UI and packaging | [Desktop and web UI](gui-shell.md) |
| Providers, models, accounts and multiple keys | [Providers and keys](providers-accounts.md) |
| Routing, protocol translation and fallback | [Gateway](gateway-routing.md) |
| Client model connections and undo | [Client connections](client-connections.md) |
| MCP and skill configuration, projects and local changes | [Library](library.md) |
| Direct and shared MCP servers | [MCP router](mcp-router.md) |
| Per-client skill distribution | [Skill router](skill-router.md) |

## Lite boundaries

[main.go](../../main.go) registers the gateway budget limiter, redaction and built-in routing strategies directly. The [CLI](../../internal/cli/main.go) dispatches gateway and Library commands. The desktop application and web server use one set of [original Magpie assets](../../internal/gui/assets). The `plugins` subdirectory there holds the bundled page scripts and styles. It has no package loader or third-party plugin runtime.

The source tree excludes the upstream agent installer, automatic client takeover, subscription sign-in, session browser, memory, artifacts, plugin runtime, backup service, cloud sync and application update system. Old releases and the [upstream base](https://github.com/yetone/magpie/tree/e5173824876368137be55ab96c36dd1e84ba25d5) remain in Git history.

The [CI workflow](../../.github/workflows/ci.yml) checks for retired source directories. [Integration tests](../../internal/gui/tests/lite.test.cjs) also exercise the navigation, CLI and authenticated HTTP handlers, including rejection of retired commands and routes. See [test coverage](../../internal/gui/tests/README.md).

## Maintain a reference

Update the owning reference in the same PR when a change alters a documented responsibility, interface, state transition, runtime path, compatibility rule, or failure behavior. An internal refactor that preserves these contracts does not require a prose change.

Keep each fact in one reference and link to it from agent instructions or other pages. Link to source files and named symbols rather than copying implementation details that change frequently. Explain field meanings and constraints that signatures alone do not express.

For a new reference, include the responsibilities and boundaries, source of truth, main runtime paths, state transitions, important constraints, and existing verification commands. Include failure and compatibility behavior where relevant. Document current behavior separately from proposed changes; the proposal belongs in its issue or PR.

## Describe a PR's semantic changes

For each affected subsystem, explain the observable change with its trigger and before/after behavior. Include changes to interfaces, state, compatibility, and failure behavior when relevant. Link the affected reference, implementation, and verification evidence. State when a refactor preserves the documented behavior.

This is an author-provided explanation that a reviewer verifies against the diff and surrounding code. It is not an automatically proven compatibility verdict.

## Review a change

1. Identify the affected subsystem and the actual runtime path, including the owner of each configuration write.
2. Compare the claimed before/after behavior with the base and head implementation. Trace relevant callers and state transitions beyond the changed lines.
3. Check that changed contracts appear in the owning reference and that source links still resolve.
4. Check that the cited tests or runtime evidence exercise the claimed behavior. Report checks that were not run.

A documentation update alone does not prove the implementation. Existing tests and runtime evidence remain necessary for behavior changes.
