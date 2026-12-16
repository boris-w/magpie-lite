# Providers and keys

For [client connections](client-connections.md), the enabled catalog supplies the known models. [Target selection](../../internal/clientconfig/target.go) checks the chosen key's model list and endpoint plan. Direct mode copies one enabled key to the selected client only after confirmation. Subsequent changes to a provider, including removal, leave the client's independent settings intact.

[Provider storage](../../internal/provider/provider.go) reads `providers.json` from the Lite configuration directory. A provider can specify endpoints, credentials, model IDs and per-model protocol settings. Use the [editor handlers](../../internal/gui/providers.go) or [provider commands](../../internal/cli/providers_cli.go) for changes. A malformed configuration is an error. Avoid replacing it with an empty provider list.

[Key accounts](../../internal/provider/keys.go) distinguish the primary key from the remaining keys. [SetKeyOrder](../../internal/provider/key_order.go) requires a full permutation of the current key identifiers. Missing, repeated and unknown IDs fail before saving. The first key must be enabled and becomes the primary. The editor sends the whole order even if a search filter or pagination hides rows.

Provider credentials authenticate upstream traffic. [Gateway keys](../../internal/cli/gateway_keys_cli.go) control downstream clients, limits and model access. The web management login is separate. Keep raw key output out of logs.

[Order tests](../../internal/provider/key_order_test.go) cover invalid permutations and routing modes. The [browser regression](../../internal/gui/tests/provider-many-keys.test.cjs) exercises a 300-key provider. The [integration test](../../internal/gui/tests/lite.test.cjs) moves a key and reads its persisted order through a separate process.
