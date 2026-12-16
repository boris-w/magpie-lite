# Magpie Lite

[English](README.md) · [下载最新版](https://github.com/boris-w/magpie-lite/releases/latest) · [GitHub Actions](https://github.com/boris-w/magpie-lite/actions/workflows/ci.yml) · [查看上游基线](https://github.com/yetone/magpie/tree/e5173824876368137be55ab96c36dd1e84ba25d5)

Magpie Lite 在 [yetone/magpie](https://github.com/yetone/magpie) 源码上精简而来，保留原版桌面和浏览器界面。用它管理 **AI 网关、MCP 服务器和 Skills**。这是独立维护的社区版本。

![原版网关页面中的模型列表和两次模拟请求](docs/lite/gateway-zh.png)

## 开始使用

1. 从 [Releases](https://github.com/boris-w/magpie-lite/releases/latest) 下载并解压。苹果芯片选 `darwin-arm64`，Intel Mac 选 `darwin-amd64`，多数 Windows 电脑选 `windows-amd64`。
2. macOS 打开 **Magpie Lite.app**，Windows 打开 **magpie.exe**。桌面窗口关闭后，可以从菜单栏或系统托盘重新打开。Linux 运行 `./magpie web --no-open`，用浏览器打开终端打印的管理链接。
3. 在「供应商 → 添加供应商」选择厂商，或填写自定义地址、API Key 和模型 ID。需要备用模型时，在「路由组」中设置顺序和策略。
4. 在「供应商」点「连接客户端」，也可以右键供应商打开。选择 Claude Code 或 Codex，核对模式、模型、地址和配置文件后点「应用」，再重启客户端。其他客户端可以从「网关」复制地址和模型 ID，OpenAI 兼容接口默认为 `http://127.0.0.1:3425/v1`。

### 直连与网关

| 模式 | 请求发往哪里 | 适合的场景 |
| --- | --- | --- |
| [**直连**](docs/lite/direct-zh.png) | 客户端直接请求选定的供应商 | 固定模型和密钥，退出 Magpie Lite 仍然可用。Claude Code 需要 Messages 接口，Codex 需要 Responses 接口。 |
| [**网关**](docs/lite/via-gateway-zh.png) | 客户端请求本机 Magpie Lite | 需要路由组、故障切换、协议转换或用量统计时使用。请保持网关运行。 |

**直连会将所选 API 密钥以明文写入客户端配置。** 供应商密钥或地址变更后，需要重新应用。此功能只在本机使用，不启动客户端。想撤销时，选择同一客户端，点「恢复原配置」并确认。恢复只处理连接相关字段，保留 MCP、权限等其他设置。详见[配置文件与恢复说明](docs/integrating.md#client-configuration-files)。

截图来自 GitHub Actions，使用模拟数据和临时端口。**请勿分享带登录参数的管理链接**，持有链接的人可以管理网关。本机应用要求填写密钥时，使用「网关」显示的值。其他设备接入时，为它们单独创建网关密钥。

macOS 包使用本地临时签名，未经 Apple 公证。Windows 包未签名。Linux 下载包内置原版 Web 界面，无需桌面环境。发布页提供 `SHA256SUMS` 用于核对文件。

## 资源库

| 原版入口 | 保留的操作 |
| --- | --- |
| [资源库 → MCP 服务器](docs/lite/mcp-zh.png) | 添加、导入、编辑和启停服务器，选择客户端，检查工具，配置 MCP 路由和查看调用记录 |
| [资源库 → 技能](docs/lite/skills-zh.png) | 创建和编辑 `SKILL.md`，从本地文件夹或 Git 仓库安装，分组、更新，选择分发对象和启用技能路由 |

资源库会读取支持的客户端目录中的 MCP 配置和技能，用于显示可导入的项目。勾选客户端或执行 `magpie library sync` 会把分配结果写入对应的配置文件或技能目录。检查或调用本地 MCP 服务器会运行你为它配置的命令。如果为 Claude Code 启用技能路由，资源库还会在其 `permissions.allow` 中管理对应的技能读取规则。只添加你信任的服务和技能。

## 与上游的区别

- 网关保留供应商、多密钥、路由组、故障回退、流式转发、协议转换、请求脱敏和用量统计。直连请求不经过这些处理。
- 这个版本从源码中移除了 Agent 安装与接管、订阅登录和导入、会话浏览、记忆、产物、通用插件系统、云同步和应用自动更新。不会为查找订阅而启动本机 Claude Code 或读取系统钥匙串。
- 应用升级请从本仓库的 [Releases](https://github.com/boris-w/magpie-lite/releases) 下载。资源库保留技能更新和修改客户端文件时的本地备份。

详细操作见[命令参考](docs/reference.md)和[接入示例](docs/integrating.md)。每次推送和拉取请求都会在 [GitHub 托管的运行器](.github/workflows/ci.yml)上执行自动检查。测试范围见[测试说明](internal/gui/tests/README.md)。

## 从源码启动

安装 [go.mod](go.mod) 指定版本或更高版本的 Go，在仓库根目录运行以下命令。

```sh
make cli
./magpie web --no-open
```

管理页默认监听 `127.0.0.1:3430`。只运行网关可执行 `./magpie serve`。构建桌面应用时，macOS 使用 `make app`，Windows 或 Linux 使用 `make build-release`。Linux 桌面版需要 GTK 3 与 WebKitGTK 4.1 开发包。

若原版 Magpie 正在使用默认端口，可以先退出原版，或为 Lite 指定另一组本机端口。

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

默认镜像可以从本地目录和公开的 GitHub 归档安装技能。要从其他 Git 仓库安装，构建时用 `docker build --build-arg WITH_GIT=1 -t magpie-lite .` 加入 Git。本地 MCP 命令所需的运行环境也要装在容器中。

容器中的资源库只能读写容器可见的文件。需要管理本机客户端时，优先使用桌面版或直接在本机运行 Web 版。

在宿主机打开容器日志中的管理链接。地址使用 `127.0.0.1:3430`，保留链接中打印的登录参数。宿主机调用容器内的模型需要创建网关密钥。示例仅将端口映射到宿主机回环地址。

## 配置和来源

默认配置目录为 `~/.config/magpie-lite`。设置了 `XDG_CONFIG_HOME` 时使用其下的 `magpie-lite` 目录。便携模式使用程序旁的 `data` 目录，请将两个版本放在不同目录。Lite 不自动迁移原版配置。

v0.3.0 沿用 v0.2.0 的 Lite 配置目录。早期 v0.1.0 原型的 `config.json` 不兼容，请在原版编辑器里重新添加供应商。

上游来源为 [yetone/magpie 的 e5173824 提交](https://github.com/yetone/magpie/tree/e5173824876368137be55ab96c36dd1e84ba25d5)。保留原作者 © 2026 yetone 的 [MIT 许可](LICENSE)和[第三方声明](THIRD_PARTY_NOTICES)。
