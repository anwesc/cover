# Cover Desktop Linux 桌面集成

Linux 可执行文件本身不像 Windows EXE 那样内嵌文件图标。此目录提供标准的用户级桌面集成：

- `cover-desktop.desktop`：freedesktop 启动器模板，`StartupWMClass=cover-desktop` 与桌面程序设置的应用身份一致。
- `icons/hicolor/`：16–512px PNG 和 scalable SVG。
- `install.sh`：无需 sudo，把程序、启动器和图标安装到当前用户目录。
- `install_test.sh`：隔离的安装、重复安装、卸载测试，已接入 CI。

## 安装

从仓库根目录执行（默认读取 `dist/cover-desktop-linux-amd64`）：

```bash
bash packaging/linux/install.sh
```

若要安装其他位置的二进制：

```bash
bash packaging/linux/install.sh --binary /path/to/cover-desktop
```

安装位置：

- 可执行文件：`${COVER_BIN_DIR:-${XDG_BIN_HOME:-$HOME/.local/bin}}/cover-desktop`
- 启动器：`${XDG_DATA_HOME:-$HOME/.local/share}/applications/cover-desktop.desktop`
- 图标：`${XDG_DATA_HOME:-$HOME/.local/share}/icons/hicolor/.../apps/cover-desktop.*`

安装器会把 `.desktop` 的 `Exec` 写成已安装二进制的绝对路径，并在系统有对应工具时刷新启动器和图标缓存。若应用菜单暂时未显示，请重新登录桌面会话。

## 卸载

```bash
bash packaging/linux/install.sh --uninstall             # 同时移除已由本脚本安装的 cover-desktop
bash packaging/linux/install.sh --uninstall --keep-binary
```

手动打包时也可以直接使用 `cover-desktop.desktop`（需保证 `cover-desktop` 在桌面会话的 PATH 中），并安装 `icons/hicolor` 到标准图标目录。

Linux 桌面版需要系统提供 GTK 4、WebKitGTK 6.0、桌面会话及 D-Bus；托盘宿主不可用时程序会自动回退为可见窗口。参见仓库根目录的 `UI.zh.md`。
