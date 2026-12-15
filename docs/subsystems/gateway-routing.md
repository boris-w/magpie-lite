# Gateway routing

The [gateway server](../../internal/gateway/gateway.go) handles model discovery and the supported Chat Completions, Responses, Messages and Gemini requests. The chosen provider model and its API settings determine the outbound protocol. [Client integration](../integrating.md) lists the common paths.

The request starts with a model name, including qualified `provider/model` IDs or `group/name`. [Decision logic](../../internal/gateway/decide.go) and [group selection](../../internal/gateway/decide_group.go) apply the configured [group](../../internal/provider/group.go), enabled models, key constraints and [routing strategies](../../internal/routes). Unavailable candidates may yield to eligible alternatives. A request with no eligible candidate receives an error.

[main.go](../../main.go) attaches the built-in budget and redaction implementations at startup. The gateway still uses request context for continuity, concurrency limits and usage. The [usage package](../../internal/usage) records gateway and MCP activity. This does not require importing client conversations.

[Integration tests](../../internal/gui/tests/lite.test.cjs) use a loopback provider and a routing group, check the advertised model IDs and exercise ordinary and streaming replies. The [workflow](../../.github/workflows/ci.yml) runs the Go routing and protocol suites.
