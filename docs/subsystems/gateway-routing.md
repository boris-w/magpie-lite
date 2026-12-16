# Gateway routing

[Client connections](client-connections.md) in Gateway mode use the local gateway URL, its client credential and a qualified model or group. In Direct mode the client contacts the upstream endpoint independently. Its calls bypass routing, limits, transformations, redaction and usage recording.

The [gateway server](../../internal/gateway/gateway.go) handles model discovery and the supported Chat Completions, Responses, Messages and Gemini requests. The chosen provider model and its API settings determine the outbound protocol. [Client integration](../integrating.md) lists the common paths.

The request starts with a model name, including qualified `provider/model` IDs or `group/name`. [Decision logic](../../internal/gateway/decide.go) and [group selection](../../internal/gateway/decide_group.go) apply the configured [group](../../internal/provider/group.go), enabled models, key constraints and [routing strategies](../../internal/routes). Unavailable candidates may yield to eligible alternatives. A request with no eligible candidate receives an error.

[main.go](../../main.go) attaches the built-in budget and redaction implementations at startup. The gateway still uses request context for continuity, concurrency limits and usage. The [usage package](../../internal/usage) records gateway and MCP activity. This does not require importing client conversations.

[Gateway keys](../../internal/access/access.go) control model access, quotas, read-only access, MCP servers and the management API. A key reserved for the retired browser extension in an older store remains unusable, including when its ID was recorded separately. Lite rejects requests to grant that scope and leaves unrelated keys alone. [Compatibility tests](../../internal/access/current_test.go) cover both formats.

[Integration tests](../../internal/gui/tests/lite.test.cjs) use a loopback provider and a routing group, check the advertised model IDs and exercise ordinary and streaming replies. The [workflow](../../.github/workflows/ci.yml) runs the Go routing and protocol suites.
