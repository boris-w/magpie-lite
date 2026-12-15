# Connect an application to Magpie Lite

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
