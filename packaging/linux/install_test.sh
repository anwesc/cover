#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
TEST_DIR=$(mktemp -d /tmp/cover-desktop-pack.XXXXXX)
trap 'rm -rf -- "$TEST_DIR"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

export XDG_DATA_HOME="$TEST_DIR/data"
export COVER_BIN_DIR="$TEST_DIR/bin with space"
FAKE_BIN="$TEST_DIR/source/cover-desktop"
mkdir -p "$(dirname "$FAKE_BIN")"
printf '#!/bin/sh\nexit 0\n' > "$FAKE_BIN"
chmod 0755 "$FAKE_BIN"

bash -n "$ROOT_DIR/packaging/linux/install.sh"
bash "$ROOT_DIR/packaging/linux/install.sh" --binary "$FAKE_BIN" > "$TEST_DIR/install.log"
cmp -s "$FAKE_BIN" "$COVER_BIN_DIR/cover-desktop" || fail "binary was not installed"
test -x "$COVER_BIN_DIR/cover-desktop" || fail "installed binary is not executable"
DESKTOP="$XDG_DATA_HOME/applications/cover-desktop.desktop"
grep -Fxq "Exec=\"$COVER_BIN_DIR/cover-desktop\"" "$DESKTOP" || fail "desktop Exec was not quoted/installed"
grep -Fxq "Icon=cover-desktop" "$DESKTOP" || fail "missing icon name"
grep -Fxq "StartupWMClass=cover-desktop" "$DESKTOP" || fail "missing window class"
grep -Fxq "Name[zh_CN]=Cover 桌面版" "$DESKTOP" || fail "missing localized name"

while IFS= read -r -d '' src; do
  rel=${src#"$ROOT_DIR/packaging/linux/icons/hicolor/"}
  cmp -s "$src" "$XDG_DATA_HOME/icons/hicolor/$rel" || fail "icon mismatch: $rel"
done < <(find "$ROOT_DIR/packaging/linux/icons/hicolor" -type f -print0)
test "$(find "$ROOT_DIR/packaging/linux/icons/hicolor" -type f | wc -l)" -eq 9 || fail "unexpected icon file count"
for size in 16 32 48 256 512; do
  test -s "$XDG_DATA_HOME/icons/hicolor/${size}x${size}/apps/cover-desktop.png" || fail "missing ${size}px icon"
done

bash "$ROOT_DIR/packaging/linux/install.sh" --binary "$FAKE_BIN" > /dev/null
bash "$ROOT_DIR/packaging/linux/install.sh" --uninstall --keep-binary > /dev/null
test ! -e "$DESKTOP" || fail "desktop file was not removed"
test ! -e "$XDG_DATA_HOME/icons/hicolor/256x256/apps/cover-desktop.png" || fail "icon was not removed"
test -x "$COVER_BIN_DIR/cover-desktop" || fail "keep-binary did not preserve the binary"
bash "$ROOT_DIR/packaging/linux/install.sh" --uninstall > /dev/null
test ! -e "$COVER_BIN_DIR/cover-desktop" || fail "uninstall left the binary"

if bash "$ROOT_DIR/packaging/linux/install.sh" --unknown > /dev/null 2>&1; then fail "unknown option accepted"; fi
bash "$ROOT_DIR/packaging/linux/install.sh" --help > /dev/null
echo "Linux desktop packaging tests passed"
