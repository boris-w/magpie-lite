# Magpie Lite commands

Use `magpie --help` for the commands built into the current executable. `magpie provider help`, `magpie group help` and `magpie library help` give the accepted fields and options. See the [entry point](../internal/cli/main.go) and [Library commands](../internal/cli/library_cli.go).

## Gateway

| Command | Effect |
| --- | --- |
| `magpie web --no-open` | Run the original browser UI with the gateway and print the private login link. |
| `magpie serve` | Run the gateway in the foreground. |
| `magpie serve --web=127.0.0.1:3430` | Serve the management UI in the same process. |
| `magpie healthcheck` | Verify that the gateway answers. |
| `magpie providers` / `magpie models` | List providers or served model IDs. |
| `magpie provider add <preset> -` | Add a preset using a key from standard input. Use `magpie presets` to list presets. |
| `magpie provider keys <id> add -` | Add multiple keys from standard input, one per line. Omitting `add` prints the keys themselves. |
| `magpie groups` | List routing groups. |
| `magpie group add demo models=relay/model-a,relay/model-b routing=order` | Create `group/demo` with an ordered fallback. Replace the example IDs first. |
| `magpie gateway-key add <name>` | Create a client key for a shared gateway. Save the returned value privately. |
| `magpie usage` | Show recorded usage. |
| `magpie version` / `magpie licenses` | Print the version or bundled notices. |

## Library

`magpie library` shows assignments. Use the original Library page to add or create skills, edit files and inspect conflicts. Commands that change assignments may write the selected clients' configuration files immediately.

| Command | Effect |
| --- | --- |
| `magpie library mcp add <name> <url> agents=<client>` | Register a remote MCP endpoint and assign it to the given client. |
| `magpie library mcp agents <name> none` | Clear client assignments while retaining the server. |
| `magpie library mcp off <name>` / `on <name>` | Disable or restore the server. |
| `magpie library mcp router on` / `off` | Change shared MCP routing. |
| `magpie library skill agents <name> <client>` | Assign a skill to a client. Use `none` to clear assignments. |
| `magpie library skill router on` / `off` | Toggle the generated skill index for supported clients. |
| `magpie library skill update <name>` | Fetch an updated copy of a remote skill. |
| `magpie library sync` | Reconcile selected client and project files from the saved Library. |

The defaults are `127.0.0.1:3425` for the gateway and `127.0.0.1:3430` for the management UI. Use `MAGPIE_ADDR` for the gateway address and `web --addr` for the management address. The [integration guide](integrating.md) describes client traffic. See [Library behavior](subsystems/library.md) for file changes.
