# Cover UI 使用说明

## 桌面版（推荐）

Windows x64 双击 `cover-desktop.exe`，需 WebView2 Runtime。Linux x64 需要 GTK 4、WebKitGTK 6.0、桌面会话和 D-Bus，运行 `chmod +x cover-desktop-linux-amd64 && ./cover-desktop-linux-amd64`。桌面版通过内嵌页面管理代理，不监听额外管理端口。与 Web 版共用数据目录，请先退出 Web 版再启动桌面版。

桌面设置支持主题、登录启动、登录静默、关闭隐藏和异常通知。
首次打开桌面界面会弹出确认，默认勾选「登录时启动 Cover」；只有用户确认后才会写入系统登录自启项，拒绝后不会反复询问。关闭隐藏启用后，右键托盘选择“退出并停止所有代理”才会停止服务；再次打开程序唤醒窗口。Linux 未检测到托盘宿主时关闭窗口直接退出。可带 `--no-tray` 启动以禁用托盘。通知受操作系统设置影响。

托盘可操作单个或全部代理、复制本地地址、启动兼容客户端。修改供应商或模型需先停止代理；已绑定客户端的代理需先解除接入才能编辑；删除已接入的代理时，确认后会先解除接入并恢复客户端配置。新代理默认勾选「随 Cover 启动」；旧版升级时会一次性把已有代理设为随 Cover 启动，之后可在代理编辑里取消。默认将 API Key 保存到系统凭据库；勾选「仅本次会话生效」时不落盘，重启后需重新输入密钥。

DSH 按 profile 分为独立的 Agent 分组：`DSH Desktop` 对应 `desktop`，`DSH Web` 对应 `web`（其他 profile 显示为 `DSH · <profile>`）。同一代理可分别接入 Desktop 和 Web，互不覆盖。Cover 会在共享的 `~/.dsh/.env` 中统一维护所有已接入 profile 的本地令牌：解除一个 profile 不会擦掉另一个 profile 的令牌，只删除 Cover 写入的 `COVER_DSH_LOCAL_KEY*` 行，其它环境变量保留。DSH 的 `cordis.patch.yml` 会包含所有插件的配置，因此 Cover 的接入、重接和解除都基于当前文件只增删 Cover 自己的 `llm-pi-ai-cover*` 条目，不再整文件回滚；绑定期间其它插件的修改会保留，也不会因此报冲突。旧版共享 `dsh` 的接入会显示为「DeepSeek Harness（旧绑定）」，解除后即可按 Desktop / Web 重新接入。DSH 要接收图片：先解除接入并停止代理，编辑代理取消「严格模式 · 阻断可识别的内联图片等媒体」，保存并启动后重新接入；Cover 会给 DSH 模型写入 `input: [text, image]`。上游模型本身也必须支持图片输入。 自定义代理会把调用方（Agent/SDK）的 `User-Agent` 原样转发给上游，其他 Cookie、X-Forwarded-For、X-Secret 等非必要请求头仍不会透传。

Copilot CLI 的模型条目会写 `name` 显示名（`Cover · 代理名 · 模型名`），重启 CLI 后在 `/model` 的 "Local and self-hosted" 分组或按名称搜索即可；也可用 `copilot --model <provider>/<model>`。VS Code 的 Copilot Chat 模型选择器不读取 `~/.copilot/providers.json`。

VS Code Copilot Chat 使用独立文件 `chatLanguageModels.json`（Windows：`%APPDATA%\Code\User\chatLanguageModels.json`，可用 `COVER_VSCODE_USER_DIR` 覆盖用户目录）。接入会追加 `vendor: customendpoint` 的 provider group，模型名是 `Cover · 代理名 · 模型名`。为避免依赖 VS Code SecretStorage，本地令牌写在模型的 `requestHeaders` 中（`X-Cover-Token`），并随文件以 0600 权限保存；不会写 `apiKey`。接入后在 Copilot Chat 的模型选择器中选择，必要时重新加载 VS Code 窗口。token 上限默认 128000 输入 / 16000 输出；若原文件有同 id 模型，会沿用其上下文窗口与最大输出。Claude Code 写入 `ANTHROPIC_BASE_URL`、`ANTHROPIC_AUTH_TOKEN`、`ANTHROPIC_MODEL` 和 `model`；`/model` 的自动发现默认关闭且只收含 `claude`/`anthropic` 的 ID，`deepseek-flash` 不会出现在自动列表里，但会作为新会话默认模型；手动切换用 `/model deepseek-flash` 或 `claude --model deepseek-flash`。

桌面端通过事件即时同步托盘操作后的界面状态。客户端徽标的“已检测到客户端”会检查 PATH 可执行文件和真实安装证据：Windows 上还会识别商店版 Codex（Appx 包注册）以及卸载注册表中指向有效 exe 的 DeepSeek Harness 安装。不会仅因 `~/.claude`、`~/.codex` 等配置目录存在就判定已安装。鼠标悬停可看检测依据；启动客户端仍需要 PATH 中有可执行命令。代理页顶部是「全部代理」和 Agent 分组页签（Codex / Claude Code / DSH Desktop / DSH Web / Copilot CLI / VS Code Copilot Chat），单行横向滚动、不再换行。右侧「显示」菜单可以勾选要显示的 Agent 分组（保存在当前浏览器 / WebView 的 localStorage）。全部代理页负责启动、停止和编辑；Agent 页列出该客户端当前绑定的代理，以及可接入的兼容代理，并提供预览、接入、解除、启动和恢复原始配置。

- Codex / Claude Code 是单槽：同时只指向一个代理，接入另一个会切换；旧代理仍可被其他客户端使用。
- Copilot CLI / VS Code Copilot Chat / DSH Desktop / DSH Web 是多槽：同一代理可被多个兼容客户端同时接入，一个客户端也可以有多个 Cover 代理；DSH 的 Desktop 和 Web 是各自独立的绑定，不再共享一个 profile 下拉。
- 已绑定客户端的代理需先解除接入，才能编辑；删除已接入的代理时，确认后会先解除接入并恢复客户端配置再删除。Codex / Claude Code 外部修改配置文件后再写入/还原会提示冲突，不会覆盖；确认后可选择强制恢复/重新接入，Cover 会先把被修改的当前配置另存到 `agent-backups/conflicts/`，再从原始基线重建。DeepSeek Harness 的 `cordis.patch.yml` 与 `.env`、Copilot CLI 的 `providers.json`、VS Code Copilot Chat 的 `chatLanguageModels.json` 采用定向清理：只删除/重建 Cover 自己的条目（DSH 还包括 `COVER_DSH_LOCAL_KEY*` 环境变量行），绑定期间其它插件、供应商、模型或环境变量的修改会保留，也不再因为外部修改报冲突。
- 如果上游是 LiteLLM 路由 DeepSeek 等不支持 Responses `text.verbosity` 的服务，在「Codex」页签的代理卡上勾选「移除 Responses 的 `text.verbosity`」，立即生效，不必先解除或停止代理；`text.format` 等其它字段仍会保留。该开关实际存在代理上，会影响这个代理的所有 Responses 请求（因为限制来自上游，而代理可能被多个客户端共享）。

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

1. 在供应商中选择官方透传（仅 OpenAI Responses 或 Anthropic Messages），或填写自己的 API 地址、协议和密钥。一个供应商可以添加多个协议能力（可各自保存地址与模型）；点「添加协议」会列出尚未添加的协议，选择后加入。每个代理只选择其中一个协议。若多个协议共用同一地址，可勾选「所有协议使用同一 API 地址」只填一次。此时模型区会出现「所有协议共用模型列表」勾选项并默认勾选；勾选后获取模型或手动增删都会同步到所有协议，取消则模型按协议分别配置。OpenAI 兼容地址一般含 `/v1`，Anthropic 通常使用域名根路径。仅本机允许 HTTP。获取模型仅查询一页，失败可手填模型 ID，不代表模型支持工具和流式。模型列表可手动添加多个 ID，获取结果会合并去重；不需要的模型可逐项点 × 删除。保存供应商时，每个有模型（或使用账号透传）的协议都会各创建一个同源、默认随 Cover 启动的代理，同协议已有代理则不重复；升级后首次打开会为已有代理的旧多协议供应商一次性补齐缺失协议，之后删除的代理不会自动复活。多协议默认代理的名称带协议后缀。已有安装会为仍存在的两个默认账号供应商各补一次代理。
2. 新建代理并选择独立端口和模型。自定义模式固定上游模型，客户端使用独立本地令牌。默认将密钥保存到系统凭据库（Windows 凭据管理器或 Linux Secret Service）；勾选「仅本次会话生效」则只在当前运行期间保留。
3. 编辑全局词库、订阅词库或单个代理专属词库。JSON、CSV 保留规则属性，TXT 用于普通词。全局更新与订阅更新对新请求生效；专属规则与供应商编辑需先解除客户端接入并停止关联代理。严格模式阻止部分可识别的媒体字段，不做 OCR 或二进制内容分析，也不检查绕过代理的流量。
4. 启动代理，打开客户端配置，先预览再写入。Codex 需要 Responses，Claude Code 需要 Messages；DSH 和 Copilot CLI 需选择 Cover 模型。DSH 按 Agent 页顶部的 `DSH Desktop`、`DSH Web` 等分组分别接入对应的 profile，无需设置环境变量；它们可以同时绑定同一代理。关闭冲突的客户端再写入，重启客户端验证。Codex 和 Claude 可沿用账号登录，Copilot 与 DSH 使用各自支持的配置方式；仅支持未压缩 HTTP JSON 和 SSE，不转换协议。
5. 切换或删除代理前先解除客户端接入并停止代理。恢复检测到外部修改会停止，需人工核对备份。独立启动依赖 PATH 中的可执行文件，不支持 Windows 批处理启动器；原生模式可能需重新登录。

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

桌面设置「版本与更新」提供显式的「检查更新」按钮、已是最新/发现版本/错误状态、稳定/预发布通道，以及按顺序回退的更新源链。更新源可填 `owner/repo` 或 HTTPS releases 地址，留空使用内置官方源（https://github.com/anwesc/cover/releases）；点击保存后会立即重新检查。自定义源只应使用可信镜像，校验和不能证明发布者身份。

## 词库订阅

全局词库页面可添加只读订阅：填写名称、HTTPS 地址、刷新间隔（仅手动/6 小时/24 小时/7 天）和是否自动应用。 词库转换示例与订阅端部署步骤见 [docs/subscriptions/README.zh.md](docs/subscriptions/README.zh.md)。支持 `cover.rules/v1` 的 JSON（`schema`、`revision`、`rules`）、规则数组和每行一条的 TXT。

默认同步后先保存待确认快照并展示新增/移除差异；点击「应用更新」才进入全局生效规则，也可放弃或回退上一版。订阅规则与本地规则合并去重，停用/删除订阅后不再生效。到期的启用订阅会在打开界面时自动同步，也可点「立即同步」。
