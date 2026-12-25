# Cover UI 使用说明

## 桌面版（推荐）

Windows x64 双击 `cover-desktop.exe`，需 WebView2 Runtime。Linux x64 需要 GTK 4、WebKitGTK 6.0、桌面会话和 D-Bus，运行 `chmod +x cover-desktop-linux-amd64 && ./cover-desktop-linux-amd64`。桌面版通过内嵌页面管理代理，不监听额外管理端口。与 Web 版共用数据目录，请先退出 Web 版再启动桌面版。

桌面设置支持主题、登录启动、登录静默、关闭隐藏和异常通知。
首次打开桌面界面会弹出确认，默认勾选「登录时启动 Cover」；只有用户确认后才会写入系统登录自启项，拒绝后不会反复询问。关闭隐藏启用后，右键托盘选择“退出并停止所有代理”才会停止服务；再次打开程序唤醒窗口。Linux 未检测到托盘宿主时关闭窗口直接退出。可带 `--no-tray` 启动以禁用托盘。通知受操作系统设置影响。

托盘可操作单个或全部代理、复制本地地址、启动兼容客户端。切换供应商或模型需在控制面板先停代理再编辑。默认将 API Key 保存到系统凭据库；勾选「仅本次会话生效」时不落盘，重启后需重新输入密钥。

桌面端通过事件即时同步托盘操作后的界面状态。每张代理卡内可直接选择兼容客户端并执行预览配置、写入配置、恢复配置和启动客户端，无需打开额外弹窗；代理停止时仅禁用写入和启动操作。

桌面版为独立 Go 模块。先在 web 目录运行 `npm ci && npm run build`，再进入 `cmd/cover-desktop`，Windows 执行 `go build -tags production -ldflags="-s -w -H windowsgui" -o cover-desktop.exe .`；Linux 执行 `CGO_ENABLED=0 go build -tags production,purego -o cover-desktop-linux-amd64 .`。该目录需单独执行 `go test ./...`。

## 浏览器版

Windows 双击 `cover-ui.exe`；Linux 在终端运行 `chmod +x cover-ui-linux-amd64 && ./cover-ui-linux-amd64`。也可以从源代码运行 `go run ./cmd/cover ui`。默认本机管理端口 18080，可指定 `--port 0 --no-browser --data-dir <独立目录>`。请用终端打印的完整链接访问，不要分享链接。关闭网页不会停止代理；Ctrl+C 停止管理进程和所有监听。不要同时用多个管理进程写同一目录。

## 账号登录（Codex / Claude Code）

Cover 默认带有「Codex · 账号登录」和「Claude Code · 账号登录」两个供应商，并各带一个默认代理。它们只保存官方地址和协议，不保存账号令牌；请先在对应客户端完成官方登录。

- Codex：选择 Responses；写入配置后使用本地 `model_providers.cover`，设置 `requires_openai_auth = true`、`supports_websockets = false`，并关闭 `enable_request_compression`。原有登录状态不会被读取、改写或复制；无需填写 Cover 的 API Key。
- Claude Code：选择 Anthropic Messages；写入配置只修改 `ANTHROPIC_BASE_URL`，保留 claude.ai 登录凭据，并由代理转发 `Authorization`、`anthropic-beta` 与 `anthropic-version`。若环境变量或 apiKeyHelper 指定了 API Key，Claude Code 可能优先使用它；请先用 `claude auth status` 核对登录方式。

账号令牌只会透传到对应官方地址，请求正文仍会脱敏。官方透传只连接 OpenAI 或 Anthropic 官方接口。

这两个默认供应商首次升级时添加一次；删除后不会再次自动恢复。也可手动勾选「官方认证透传」重新添加。

## 配置流程

1. 在供应商中选择官方透传（仅 OpenAI Responses 或 Anthropic Messages），或填写自己的 API 基址、协议和密钥。OpenAI 兼容基址一般含 `/v1`，Anthropic 通常使用域名根路径。仅本机允许 HTTP。获取模型仅查询一页，失败可手填模型 ID，不代表模型支持工具和流式。保存新供应商时，如果已有模型（或使用账号透传），会自动创建一个同源、默认停止的代理；已有安装会为仍存在的两个默认账号供应商各补一次代理。
2. 新建代理并选择独立端口和模型。自定义模式固定上游模型，客户端使用独立本地令牌。默认将密钥保存到系统凭据库（Windows 凭据管理器或 Linux Secret Service）；勾选「仅本次会话生效」则只在当前运行期间保留。
3. 编辑全局词库或单个代理专属词库。JSON、CSV 保留规则属性，TXT 用于普通词。全局更新对新请求生效；专属规则与供应商编辑需先停止关联代理。严格模式阻止部分可识别的媒体字段，不做 OCR 或二进制内容分析，也不检查绕过代理的流量。
4. 启动代理，打开客户端配置，先预览再写入。Codex 需要 Responses，Claude Code 需要 Messages；DSH 和 Copilot CLI 需选择 Cover 模型。DSH 默认 web profile，可用 DSH_PROFILE 指定。关闭冲突的客户端再写入，重启客户端验证。Codex 和 Claude 可沿用账号登录，Copilot 与 DSH 使用各自支持的配置方式；仅支持未压缩 HTTP JSON 和 SSE，不转换协议。
5. 切换或删除代理前先恢复原配置。恢复检测到外部修改会停止，需人工核对备份。独立启动依赖 PATH 中的可执行文件，不支持 Windows 批处理启动器；原生模式可能需重新登录。

管理数据默认保存在共享配置目录 `cover-ui`：Windows 使用 `%USERPROFILE%\.config\cover-ui`，Linux 默认使用 `$XDG_CONFIG_HOME/cover-ui`（通常为 `~/.config/cover-ui`）。升级后会先把旧的 Windows `%APPDATA%\cover-ui` 自动迁移到新位置；若新目录已有数据则不覆盖。目录包含本地令牌、词库及可能包含原凭据的客户端备份，务必限制目录权限，不要提交或分享。代理统计为当前运行实例累计值，重启清零。

## 构建

前端已内嵌。修改前端后在 `web` 目录运行 `npm ci`、`npm test`、`npm run build`，同步提交 dist。仓库根目录执行 `go test ./...`，再执行 `go build -o cover-ui.exe ./cmd/cover-ui` 或 `GOOS=linux GOARCH=amd64 go build -o cover-ui-linux-amd64 ./cmd/cover-ui`。

Linux 桌面启动器和图标可通过用户级安装器补齐（无需 sudo）：
```bash
bash packaging/linux/install.sh
```
脚本安装 `~/.local/bin/cover-desktop`、`~/.local/share/applications/cover-desktop.desktop` 及 hicolor 图标；`--uninstall` 可卸载。执行前请确认已下载或构建好 `dist/cover-desktop-linux-amd64`，也可以用 `--binary` 指定其他路径。详见 `packaging/linux/README.md`。

## 更新

发布流水线会构建 CLI、管理界面和桌面版归档，并生成 SHA-256 `checksums.txt`。桌面版启动后会检查最新 GitHub Release；发现新版本时显示提示，用户确认后下载、校验并自动替换重启。当前版本和提交信息在发布构建中注入。
