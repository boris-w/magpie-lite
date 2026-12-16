# Magpie Lite

[简体中文](README.zh-CN.md) · [Download](https://github.com/boris-w/magpie-lite/releases/latest) · [GitHub Actions](https://github.com/boris-w/magpie-lite/actions/workflows/ci.yml) · [Upstream source](https://github.com/yetone/magpie/tree/e5173824876368137be55ab96c36dd1e84ba25d5)

Magpie Lite is a smaller, independently maintained edition of [yetone/magpie](https://github.com/yetone/magpie). It keeps the original desktop and browser interface for managing the **AI gateway, MCP servers and skills**.

![The original Gateway page with the model list and two simulated requests](docs/lite/gateway-en.png)

## Getting started

1. Download an archive from [Releases](https://github.com/boris-w/magpie-lite/releases/latest) and extract it. Use `arm64` for Apple silicon and `amd64` for Intel Macs and most Windows PCs.
2. On macOS open **Magpie Lite.app**. On Windows open **magpie.exe**. On Linux run `./magpie web --no-open` and open the private management link it prints. The desktop app also lives in the menu bar or system tray.
3. In **Providers → Add provider** pick a vendor or enter a custom base URL, key and model IDs. Use **Routing groups** to combine models or configure fallback.
4. Open **Providers → Connect client**, or right-click a provider. Choose Claude Code or Codex. Review the mode, model, endpoint and file, select **Apply**, then restart the client. For other clients, copy the base URL and a model ID from **Gateway**. The default OpenAI-compatible base is `http://127.0.0.1:3425/v1`.

### Direct and gateway connections

| Mode | Where requests go | When to use it |
| --- | --- | --- |
| [**Direct**](docs/lite/direct-en.png) | From the client to the selected provider | Use a fixed model and key, even after quitting Magpie Lite. Claude Code needs Messages. Codex needs Responses. |
| [**Gateway**](docs/lite/via-gateway-en.png) | From the client to Magpie Lite on this machine | Use routing groups, fallback, protocol conversion or usage reports. Keep the gateway running. |

**Direct saves the selected API key as plain text in the client file.** Apply again after rotating the key or changing the provider URL. This local action never launches the client. To undo, choose the same client, select **Restore previous settings** and confirm. It keeps other edits such as MCP servers and permissions. See [client configuration files](docs/integrating.md#client-configuration-files).

GitHub Actions captures these screenshots with simulated traffic and temporary ports. Keep the management link private. It grants control of your gateway. When a client requires a key on loopback, use the value shown on the Gateway page. Use a named gateway key for other machines.

The macOS archives are ad-hoc signed and have no Apple notarization. Windows builds are unsigned. Linux downloads include the same web UI and run without a desktop. Verify the download with `SHA256SUMS`.

## Library

| Original page | What you can do |
| --- | --- |
| [Library → MCP servers](docs/lite/mcp-en.png) | Add, import, edit and toggle servers. Choose clients, inspect tools, configure the MCP router and view calls. |
| [Library → Skills](docs/lite/skills-en.png) | Create and edit `SKILL.md`, install from a local folder or Git, organize groups, update skills and configure distribution or the skill router. |

The Library reads MCP settings and skill folders in supported clients to find existing entries. Selecting clients or running `magpie library sync` writes the assigned entries to their configuration or skill directories. Checking or calling a local MCP server runs the command you configured for it. When routing skills to Claude Code, the Library also manages the corresponding read rules in `permissions.allow`. Use servers and skills you trust.

## Scope

- The gateway keeps the provider editor, multiple keys, model routing, fallback, streaming, protocol translation, request redaction and usage reports. Direct requests bypass this processing.
- This source tree drops agent installation and takeover, subscription login and import, session browsing, memory, artifacts, the general plugin runtime, cloud sync and the application updater. Lite does not launch Claude Code or read system keychains to discover subscriptions.
- Download application updates from [Releases](https://github.com/boris-w/magpie-lite/releases). The Library retains skill updates and local backups when editing client files.

See the [command reference](docs/reference.md), [integration examples](docs/integrating.md) and [implementation notes](docs/subsystems/README.md). [CI](.github/workflows/ci.yml) runs on GitHub-hosted runners for pushes and pull requests. The [test guide](internal/gui/tests/README.md) describes its coverage.

## Start from source

Use the Go version in [go.mod](go.mod) or newer. Run these commands in the repository root.

```sh
make cli
./magpie web --no-open
```

The browser UI normally listens on `127.0.0.1:3430`. Run `./magpie serve` for just the gateway. To build the desktop app, run `make app` on macOS or `make build-release` on Windows or Linux with the required native build tools. Linux desktop builds need GTK 3 and WebKitGTK 4.1 development packages.

If another instance already uses either port, quit it first or choose other local ports.

```sh
MAGPIE_ADDR=127.0.0.1:4425 ./magpie web --addr 127.0.0.1:4430 --no-open
```

## Docker

```sh
docker build -t magpie-lite .
docker run --rm --name magpie-lite -v magpie-lite-data:/config \
  -p 127.0.0.1:3425:3425 -p 127.0.0.1:3430:3430 \
  magpie-lite serve --web=0.0.0.0:3430
```

The default image can install skills from local folders and public GitHub archives. For other Git repositories, include Git with `docker build --build-arg WITH_GIT=1 -t magpie-lite .`. Local MCP commands need their runtimes inside the container.

The Library inside Docker only sees files available in the container. To manage local clients, use the desktop app or run the web UI directly on the host.

Open the management link from the container log on the host using `127.0.0.1:3430` and the printed query string. Create a gateway key for calls from the host. Both published ports are limited to the host's loopback address.

## Data and attribution

The default configuration directory is `~/.config/magpie-lite`, or `$XDG_CONFIG_HOME/magpie-lite` when set. Portable installations use the adjacent `data` directory. Keep separate directories for Lite and upstream Magpie. Lite leaves the original installed configuration in place. Version 0.3.0 uses the same Lite configuration directory as 0.2.0. The prototype 0.1.0 `config.json` is not migrated. Add providers again using Magpie's editor.

Based on [yetone/magpie at e5173824](https://github.com/yetone/magpie/tree/e5173824876368137be55ab96c36dd1e84ba25d5). Copyright © 2026 yetone. Distributed under the [MIT license](LICENSE), with [third-party notices](THIRD_PARTY_NOTICES).
