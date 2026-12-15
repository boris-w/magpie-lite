<div align="center">
  <img src="internal/console/web/bird.svg" alt="" width="76">
  <h1>Magpie Lite</h1>
  <p><strong>一个本地 AI 网关，在浏览器里管理供应商、模型和备用路由。</strong></p>
  <p>Local AI gateway for OpenAI Chat, Responses, Anthropic Messages and Gemini. One binary, no runtime dependencies.</p>
  <p><a href="https://github.com/boris-w/magpie-lite/releases/latest">下载</a> · <a href="#快速开始">快速开始</a> · <a href="#接入客户端">接入客户端</a> · <a href="LICENSE">MIT</a></p>
</div>

把常用模型命名为 `daily`，在客户端选一次。以后换供应商、换模型或加备用，只需改管理页里的这个别名。

Magpie Lite 是基于 [yetone/magpie](https://github.com/yetone/magpie) 的独立精简版。一个 Go 进程内置中文管理页，只监听本机。无需 Node.js、Docker 或数据库。只使用你主动添加的 API 和本地模型，不读取订阅登录态，不修改客户端配置。

![Magpie Lite 首次启动时的供应商管理页](docs/console.png)

## 快速开始

1. 在 [Releases](https://github.com/boris-w/magpie-lite/releases/latest) 下载对应平台的压缩包并解压。进入解压后的目录，在终端运行 `./magpie-lite`，Windows PowerShell 使用 `.\magpie-lite.exe`。
2. 打开终端显示的**完整管理链接**。添加供应商，填 API 根地址和密钥。点击「获取模型列表」勾选要开放的模型，或者直接输入模型 ID。本机 Ollama 可使用预设并留空密钥。
3. 点击供应商行的播放图标查看和测试模型。测试会发送一条简短请求，所选供应商可能收费。
4. 在「模型别名」里创建 `daily`，选一个首选模型。打开「接入指南」，复制对应的地址、**网关密钥**和模型 ID 到客户端。

保持终端运行，按 Ctrl+C 停止。找不到管理链接时，另开终端运行 `./magpie-lite -url`。如果启动时指定了 `-port` 或 `-config`，查看链接时使用相同参数。

| 系统 | Apple 芯片 / ARM64 | Intel / AMD 64 位 |
| --- | --- | --- |
| macOS | `darwin-arm64` | `darwin-amd64` |
| Linux | `linux-arm64` | `linux-amd64` |
| Windows | `windows-arm64` | `windows-amd64` |

发布包附带 SHA-256 校验值。macOS 和 Windows 版本未使用开发者证书签名，macOS 版本未经 Apple 公证。也可以使用 Go 1.24 或更新版本从源码运行。

```sh
git clone https://github.com/boris-w/magpie-lite.git
cd magpie-lite
go run .
```

或者通过 Go 安装到 `GOBIN` 或 `GOPATH/bin`。

```sh
go install github.com/boris-w/magpie-lite@latest
magpie-lite
```

## 接入客户端

默认监听 `127.0.0.1:3426`，可与使用 3425 端口的原版并行运行。客户端只需使用网关密钥，供应商密钥由网关按目标添加。

| 客户端 | Base URL | 网关接口 |
| --- | --- | --- |
| OpenAI Chat | `http://127.0.0.1:3426/v1` | `POST /v1/chat/completions` |
| OpenAI Responses | `http://127.0.0.1:3426/v1` | `POST /v1/responses` |
| Anthropic Messages | `http://127.0.0.1:3426` | `POST /v1/messages` |
| Gemini | `http://127.0.0.1:3426` | `POST /v1beta/models/{model}:generateContent` 和 `:streamGenerateContent?alt=sse` |

创建 `daily` 后，可用下面的 Bash 命令试一次。第一步粘贴「复制密钥」取得的网关密钥，输入时不回显。

```bash
read -rsp 'Gateway key > ' MAGPIE_KEY
echo
curl http://127.0.0.1:3426/v1/models -H "Authorization: Bearer $MAGPIE_KEY"
curl -N http://127.0.0.1:3426/v1/chat/completions \
  -H "Authorization: Bearer $MAGPIE_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"daily","messages":[{"role":"user","content":"Hello"}],"stream":true}'
unset MAGPIE_KEY
```

- **模型 ID** 使用 `供应商标识/上游模型ID`，如 `ollama/qwen3:8b`。没有重名时也可以直接使用不含斜杠的上游模型 ID。`GET /v1/models` 和 `GET /v1beta/models` 只列出已启用且可路由的模型和别名。
- **备用切换** 只对显式配置的别名生效。每个别名最多四个目标，按顺序跳过已停用的供应商。连接失败或上游返回 429、500、502、503、504、529 时尝试下一个目标。收到成功响应头后不再切换，即使之后断流。只添加允许接收该请求的备用供应商，网络中断时无法保证上游没有计费。
- **协议转换** 同协议转发保留上游响应和扩展字段。跨协议会转换常用文本、图片、函数调用和用量，支持 SSE 与普通 JSON。供应商专有工具、思考签名、文件引用等不保证跨协议兼容。依赖 `previous_response_id` 时请选择原生 Responses 上游。
- **选择上游协议** 仅支持 Chat 的兼容服务选 `Chat Completions`，仅支持 Responses 的选 `Responses`。`Chat + Responses` 会为 Responses 客户端使用原生 Responses，其他客户端走 Chat。API 根地址需包含版本路径，例如 `https://api.example.com/v1`，不要再加 `/chat/completions`。只填域名时默认添加 `/v1`，Gemini 添加 `/v1beta`。
- **用量** 只统计本次进程运行期间已路由的请求。最近 100 条记录保存在内存中，不保存请求正文或回复。用量取自上游返回值，部分上游不报告用量。Chat 流式调用可在请求中设置 `"stream_options":{"include_usage":true}`。`count_tokens` 和 `countTokens` 只返回本地估算，并附带 `X-Magpie-Estimated: true`，不用于计费。

## 配置和隐私

首次启动生成独立的管理密钥和网关密钥。管理链接含管理密钥，拥有它的人可以更改路由并取得网关密钥。请勿分享链接、配置文件或包含链接的终端截图。「接入指南」可以重置网关密钥，旧密钥随即失效。

| 系统 | 配置文件 |
| --- | --- |
| macOS | `~/Library/Application Support/magpie-lite/config.json` |
| Linux | `$XDG_CONFIG_HOME/magpie-lite/config.json`，默认 `~/.config/magpie-lite/config.json` |
| Windows | `%AppData%\magpie-lite\config.json` |

密钥以明文保存在本机 JSON 文件里，新建文件在 Unix 上权限为 `0600`。请使用私有用户目录。远程供应商要求 HTTPS，本机回环地址可用 HTTP。请勿把本服务直接转发到公网。

管理页保存后立即生效。要手动编辑文件，请先停止进程。可用 `./magpie-lite -port 4426 -config /path/to/config.json` 单独指定端口和文件。每个实例使用自己的配置文件。

## 开发与来源

```sh
go test -race ./...
go vet ./...
go build -trimpath -o magpie-lite .
```

测试使用临时目录和本地模拟供应商，无需真实 API 密钥。管理页位于 `internal/console/web`，编译时直接嵌入。`scripts/package.sh v0.1.0` 在 macOS 或 Linux 本地生成六个平台的发布包，需要 `tar`、`zip` 和 `shasum`。

本项目以 [Magpie 当前快照 ed65f8b](https://github.com/yetone/magpie/tree/ed65f8b0ee853524c88dc3fd1030b9e54be3559f) 的 SSE 读写、流内错误识别、并行工具参数、缓存用量和 Gemini 字段处理为基础，结合 [v0.1.0](https://github.com/yetone/magpie/tree/v0.1.0) 的精简协议层和测试。配置、路由、管理页和打包可独立维护。未引入上游的桌面外壳、插件、账号发现和自动更新。感谢 yetone 与 Magpie 贡献者。原始版权声明保留在 [MIT 许可证](LICENSE) 中。
