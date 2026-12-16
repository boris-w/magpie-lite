# Connect an application to Magpie Lite

## Client configuration files

Open **Providers → Connect client** in the desktop app or on the local management page. Choose Claude Code or Codex, then **Direct** or **Gateway**. The preview shows the file, endpoint and model. Only **Apply** changes the file. Restart the client to pick up the new settings. You can choose a different mode for each client.

- [Claude Code](https://code.claude.com/docs/en/env-vars) uses `~/.claude/settings.json` or the directory in `CLAUDE_CONFIG_DIR`. Lite sets `env.ANTHROPIC_BASE_URL`, `ANTHROPIC_MODEL` and one of `ANTHROPIC_API_KEY` or `ANTHROPIC_AUTH_TOKEN`. It removes the other authentication variable from this file while connected. A shell or project setting can take precedence.
- [Codex](https://developers.openai.com/codex/config-reference/) uses `~/.codex/config.toml` or the directory in `CODEX_HOME`. Lite sets `model`, `model_provider` and the dedicated `[model_providers.magpie_lite]` table with `wire_api = "responses"` and `experimental_bearer_token`. An existing unrelated table with that name blocks the change. Lite leaves `auth.json` alone.

**Direct** copies one enabled provider key in plain text and uses its upstream model ID. The client must support the provider's API. Use an HTTPS or loopback endpoint. Custom headers, cloud signing and routing groups require **Gateway**. Direct requests bypass Lite's fallbacks, budgets, redaction and usage reports. Changing or removing a provider in Lite leaves the client copy in place until you apply again or restore.

**Gateway** writes the local gateway address and credential with a qualified model ID. The provider key stays in Lite. If the gateway key or address changes, apply again. For other machines and containers, configure the client manually with its own gateway key.

**Restore previous settings** returns the connection fields to their values before the first change. The original fields may include an old API key. Keep the client file and `client-connections/` under the Lite configuration directory private. On Unix, Lite writes both files with mode `0600`. Restoration removes its saved record. Other settings, including MCP servers, are preserved. You can restore even after deleting the last provider. If the connection fields were edited elsewhere, Lite stops to avoid overwriting them. If a file or provider changes during preview, review a fresh preview before applying.

## Manual gateway setup

Add a provider and enable its models. Open **Gateway** and copy the base URL and a model ID into the application. Choose a specific provider using `provider/model` or use `group/name` for a routing group.

The default OpenAI-compatible base URL is `http://127.0.0.1:3425/v1`. For an SDK that takes a host and adds the API prefix, use `http://127.0.0.1:3425`. The management URL printed by `magpie web` has a separate login and should stay private.

## Try a loopback request

The default local setup accepts `magpie` as the placeholder for clients that require a key. If you configured a gateway key, substitute that value through `MAGPIE_CLIENT_KEY`. Keep the provider's own key in its provider configuration.

```sh
base=http://127.0.0.1:3425/v1
curl -fsS "$base/models" \
  -H "Authorization: Bearer ${MAGPIE_CLIENT_KEY:-magpie}"
```

Replace `group/demo` with a model ID from the response. This request calls the configured provider and can incur usage charges.

```sh
curl -fsS "$base/chat/completions" \
  -H "Authorization: Bearer ${MAGPIE_CLIENT_KEY:-magpie}" \
  -H 'Content-Type: application/json' \
  -d '{"model":"group/demo","messages":[{"role":"user","content":"Hello"}]}'
```

For streaming, set `"stream": true` in the JSON and add `-N` to curl. The [integration tests](../internal/gui/tests/lite.test.cjs) use a simulated provider on loopback.

## Choose a protocol

| Client API | Gateway request |
| --- | --- |
| Model listing | `GET /v1/models` |
| OpenAI Chat Completions | `POST /v1/chat/completions` |
| OpenAI Responses | `POST /v1/responses` |
| Anthropic Messages | `POST /v1/messages` |
| Gemini | `POST /v1beta/models/{model}:generateContent` |

See [registered gateway routes](../internal/gateway/gateway.go) and [routing behavior](subsystems/gateway-routing.md). When using a remote machine, configure sharing explicitly and create a gateway key for that client. Keep the management link out of client configuration.

## MCP and skills

Open **Library → MCP servers** to add a command or a remote server and select the clients that should receive it. For a client outside the local list, enable the [MCP router](subsystems/mcp-router.md) and copy the address from its panel. Review the tool access granted to that client.

Open **Library → Skills** to author, import or update a skill. Select clients to distribute its files or use the [skill router](subsystems/skill-router.md). The Library only sees paths available to the running process. A gateway in a container cannot edit client folders on the host unless you provide those paths.

[Command reference](reference.md) · [Project overview](../README.md)
