# Magpie Lite

[English](README.md) · [下载最新版](https://github.com/boris-w/magpie-lite/releases/latest) · [查看上游基线](https://github.com/yetone/magpie/tree/e5173824876368137be55ab96c36dd1e84ba25d5)

基于 [yetone/magpie](https://github.com/yetone/magpie) 精简的 AI 网关管理版，由社区独立维护。沿用原版桌面应用和浏览器界面，保留供应商、路由、路由组、网关、用量和相关设置。

![Magpie Lite 原版网关页面，展示本地模拟的两次请求](docs/lite/gateway-zh.png)

## 开始使用

1. 从 [Releases](https://github.com/boris-w/magpie-lite/releases/latest) 下载并解压。苹果芯片选 `darwin-arm64`，Intel Mac 选 `darwin-amd64`，多数 Windows 电脑选 `windows-amd64`。
2. macOS 打开 **Magpie Lite.app**，Windows 打开 **magpie.exe**。桌面窗口关闭后，可以从菜单栏或系统托盘重新打开。Linux 运行 `./magpie web --no-open`，用浏览器打开终端打印的管理链接。
3. 在「供应商 → 添加供应商」选择厂商，或填写自定义地址、API Key 和模型 ID。需要备用模型时，在「路由组」中设置顺序和策略。
4. 从「网关」复制地址和模型 ID 到客户端。OpenAI 兼容接口默认地址为 `http://127.0.0.1:3425/v1`。在「路由」查看实时分配，在「用量」查看请求和费用。

截图使用模拟数据和临时端口。**请勿分享带登录参数的管理链接**，持有链接的人可以管理网关。本机应用要求填写密钥时，使用「网关」显示的值。其他设备接入时，为它们单独创建网关密钥。

macOS 包使用本地临时签名，未经 Apple 公证。Windows 包未签名。Linux 下载包内置原版 Web 界面，无需桌面环境。发布页提供 `SHA256SUMS` 用于核对文件。

## 精简范围

- 保留原版供应商编辑器、多密钥、模型列表、路由组、故障回退、协议转换和流式转发。
- 关闭本机 Agent 管理与自动接管。Lite 不自动发现 Claude Code、Codex 等客户端的订阅登录，也不为此读取系统钥匙串。客户端连接地址由你手动设置。
- 移除会话、资料库、产物和插件管理入口，关闭云同步和原版自动更新。以后可从本仓库的发布页下载新版本。

上游源码和历史仍保留在仓库中，便于同步网关修复。具体构建方式见[精简说明](docs/subsystems/gateway-only.md)。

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

在宿主机打开容器日志中的管理链接。地址使用 `127.0.0.1:3430`，保留链接中打印的登录参数。宿主机调用容器内的模型需要创建网关密钥。示例仅将端口映射到宿主机回环地址。

## 配置和来源

默认配置目录为 `~/.config/magpie-lite`。设置了 `XDG_CONFIG_HOME` 时使用其下的 `magpie-lite` 目录。便携模式使用程序旁的 `data` 目录，请将两个版本放在不同目录。Lite 不自动迁移原版配置。

从 v0.2.0 起，本仓库直接基于上游 Magpie 源码精简。早期 v0.1.0 原型的 `config.json` 不兼容，请在原版编辑器里重新添加供应商。

上游来源为 [yetone/magpie 的 e5173824 提交](https://github.com/yetone/magpie/tree/e5173824876368137be55ab96c36dd1e84ba25d5)。保留原作者 © 2026 yetone 的 [MIT 许可](LICENSE)和[第三方声明](THIRD_PARTY_NOTICES)。
