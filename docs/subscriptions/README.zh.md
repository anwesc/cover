# Cover 词库订阅端

本目录不包含实际词库数据。词库文件请自己保管，不要提交到公开仓库。

## 方案一：静态托管

把 `cover.rules/v1` 的 JSON（或规则数组 / TXT）上传到可 HTTPS GET 的静态位置，例如 GitHub Pages、Gist Raw、对象存储或 Nginx。Cover 由后台请求，不需要 CORS。

- 地址必须是文件 URL，不是目录页。
- 非 localhost 必须 HTTPS。
- 建议响应带 `Content-Type: application/json; charset=utf-8`；有 ETag 时 Cover 会发 `If-None-Match`，可返回 304。
- GitHub Pages 示例：把文件放进仓库 `docs/subscriptions/`，Settings → Pages 选择分支和 `/docs`，地址为 `https://<用户>.github.io/<仓库>/subscriptions/<文件名>.json`。
- 本机验证：`python -m http.server 8788 --directory docs/subscriptions`，订阅 URL 用 `http://127.0.0.1:8788/<文件名>.json`（仅 localhost 允许 HTTP）。

## 方案二：内置订阅服务器

`scripts/cover-rules-server.mjs` 是无依赖的 Node 服务，文件内容由 `--file` 指定（不会内嵌任何词条）：

```powershell
$env:COVER_RULES_TOKEN = "<一个随机长串>"
node scripts/cover-rules-server.mjs --file dist/private-rules/your-rules.json --port 8788
```

默认监听 `127.0.0.1:8788`，路径 `/cover-rules.json`，所以本机订阅地址是：

```text
http://127.0.0.1:8788/cover-rules.json?token=<同一个 token>
```

不设置 `COVER_RULES_TOKEN` 时不校验 token。脚本每次请求都会重新读取文件并计算 ETag：替换文件即发布新 revision，同一 ETag 的条件请求返回 304。支持 GET/HEAD，`/healthz` 永远返回 `ok`。

## HTTPS 部署

远程设备访问 Cover 的订阅地址必须使用 HTTPS；只有 `127.0.0.1` 允许 HTTP。

### Caddy 自动 TLS（推荐）

1. 把 `rules.example.com` 的 DNS A/AAAA 指向服务器公网 IP；放行入站 TCP 80、443（Windows 防火墙/云安全组同样要放行）。
2. 在本机启动 Node 服务（默认只监听 `127.0.0.1:8788`，不要暴露它）：

```powershell
$env:COVER_RULES_TOKEN = "<随机长串>"
node scripts/cover-rules-server.mjs --file dist/private-rules/your-rules.json --port 8788
```

3. 新建 `Caddyfile`：

```caddy
rules.example.com {
    reverse_proxy 127.0.0.1:8788
}
```

4. 启动 Caddy；它会自动申请并续期 Let's Encrypt 证书：

```powershell
caddy run --config Caddyfile
```

5. Cover 填 `https://rules.example.com/cover-rules.json?token=<随机长串>`。

### Node 直接 TLS

已拿到 CA 签发证书（`fullchain.pem` / `privkey.pem`）时：

```powershell
$env:COVER_RULES_TOKEN = "<随机长串>"
node scripts/cover-rules-server.mjs --file dist/private-rules/your-rules.json `
  --host 0.0.0.0 --port 8443 `
  --cert C:\certs\fullchain.pem --key C:\certs\privkey.pem
```

订阅地址形如 `https://域名:8443/cover-rules.json?token=<随机长串>`。证书必须被系统信任；自签名证书 Cover 默认不接受。

### 没有公网域名：临时隧道

```powershell
cloudflared tunnel --url http://127.0.0.1:8788
```

把输出里的 `https://xxx.trycloudflare.com` 加上 `/cover-rules.json?token=<随机长串>` 即可。临时隧道重启后地址会变化。

### 验证

```powershell
curl.exe -i "https://rules.example.com/cover-rules.json?token=<随机长串>"
```

看到 `HTTP/1.1 200 OK` 和完整 JSON 即部署成功。

可用参数：`--file`（必填）、`--port`、`--host`、`--route`、`--cert`、`--key`；`COVER_RULES_FILE` / `COVER_RULES_PORT` / `COVER_RULES_HOST` 也可设默认值。`--port 0` 会选取一个空闲端口。

## 词库格式与更新

- 推荐 `cover.rules/v1`：`{"schema":"cover.rules/v1","revision":"...","rules":[{"value":"...","regex":false,"ignoreCase":true}]}`。也支持规则数组或每行一条的 TXT。
- 每条规则只有 `value`、`regex`、`ignoreCase` 三个字段；Cover 不支持自定义替换文本。命中后使用自己的 `⟦RG:…⟧` 占位符并在会话内还原。
- 限制：文件不超过 2 MiB、最多 5000 条、value 不超过 4096 字符。
- 手动导入：全局词库 → 导入，使用纯规则 JSON 数组。订阅：全局词库 → 词库订阅 → 填名称和 URL → 立即同步 → 核对差异 → 应用更新。默认 `同步后自动应用` 关闭；启用状态的订阅规则才进入全局生效词库。
- 更新源内容后 revision 变化，再点立即同步；不需要改 URL。可回退上一版或停用/删除订阅。

## 转换脚本

如果源词库是 JSON 数组（每项至少含字符串 `value`）：

```powershell
node scripts/cover-glossary-build.mjs <源词库.json> dist/private-rules
```

会生成 `cover-glossary.rules.json`（供全局词库手动导入）和 `cover-glossary.subscription.json`（供订阅端托管），并自动加 `cover.rules/v1` 与内容 hash 生成的 revision。默认输出目录是 git 忽略的 `dist/private-rules/`；请勿把生成文件提交到公开仓库。

## 隐私注意

词库内容本身可能敏感。公开 Gist / Pages / 仓库会公开词表。Cover 不支持自定义 Authorization 请求头；内置服务器的 token 通过 URL 的 `?token=` 传入，URL 会显示在 Cover 设置里，请当作秘密。更稳妥的是把端点放在私有网络或不可猜测路径后。

## 测试

```powershell
node --test scripts/cover-rules-server.test.mjs
```
