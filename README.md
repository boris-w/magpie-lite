# Magpie Lite

[简体中文](README.zh-CN.md) · [Download](https://github.com/boris-w/magpie-lite/releases/latest) · [Upstream source](https://github.com/yetone/magpie/tree/e5173824876368137be55ab96c36dd1e84ba25d5)

An independent, gateway-only build of [Magpie](https://github.com/yetone/magpie). The desktop app and the browser use Magpie's original interface. Manage providers, keys and model routing in one place, then point your clients at the gateway.

![Magpie Lite gateway showing two calls to local test providers](docs/lite/gateway-en.png)

## Getting started

1. Download an archive from [Releases](https://github.com/boris-w/magpie-lite/releases/latest) and extract it. Use `arm64` for Apple silicon and `amd64` for Intel Macs and most Windows PCs.
2. On macOS open **Magpie Lite.app**. On Windows open **magpie.exe**. On Linux run `./magpie web --no-open` and open the private management link it prints. The desktop app also lives in the menu bar or system tray.
3. In **Providers → Add provider** pick a vendor or enter a custom base URL, key and model IDs. Use **Routing groups** to combine models or configure fallback.
4. In **Gateway** copy the base URL and a model ID. The default OpenAI-compatible base is `http://127.0.0.1:3425/v1`. **Routing** shows live decisions and **Usage** shows requests and costs.

The screenshot uses test data and temporary ports. Keep the management link private. It grants control of your gateway. When a client requires a key on loopback, use the value shown on the Gateway page. Use a named gateway key for other machines.

The macOS archives are ad-hoc signed and have no Apple notarization. Windows builds are unsigned. Linux downloads include the same web UI and run without a desktop. Verify the download with `SHA256SUMS`.

## Scope

Lite keeps Magpie's provider editor, API-key management, model catalog, routing groups, fallback, protocol handling and streaming. It does not manage installed agents, discover their subscription logins or use the system keychain for them. Sessions, Library, Artifacts, the plugin manager, cloud sync and upstream self-updates are disabled. Configure client apps separately.

The source tree retains upstream packages and history. The [build notes](docs/subsystems/gateway-only.md) describe how the release excludes unused features.

## Start from source

Use the Go version in [go.mod](go.mod) or newer. Run these commands in the repository root.

```sh
make cli
./magpie web --no-open
```

The browser UI normally listens on `127.0.0.1:3430`. Run `./magpie serve` for just the gateway. To use the upstream desktop build instead, run `make app` on macOS or `make build-release` on Windows or Linux with the required native build tools. Linux desktop builds need GTK 3 and WebKitGTK 4.1 development packages.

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

Open the management link from the container log on the host using `127.0.0.1:3430` and the printed query string. Create a gateway key for calls from the host. Both published ports are limited to the host's loopback address.

## Data and attribution

The default configuration directory is `~/.config/magpie-lite`, or `$XDG_CONFIG_HOME/magpie-lite` when set. Portable installations use the adjacent `data` directory. Keep separate directories for Lite and upstream Magpie. Lite leaves the original installed configuration in place. Version 0.2.0 supersedes this repository's earlier 0.1.0 prototype. Its `config.json` is not migrated. Add providers again using Magpie's editor.

Based on [yetone/magpie at e5173824](https://github.com/yetone/magpie/tree/e5173824876368137be55ab96c36dd1e84ba25d5). Copyright © 2026 yetone. Distributed under the [MIT license](LICENSE), with [third-party notices](THIRD_PARTY_NOTICES).
