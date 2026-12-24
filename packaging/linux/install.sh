#!/usr/bin/env bash
# Install Cover Desktop for the current Linux user (no root required).
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: packaging/linux/install.sh [--binary PATH] [--uninstall] [--keep-binary]

Install the Cover Desktop executable, hicolor icons and a freedesktop .desktop entry
under XDG_BIN_HOME/COVER_BIN_DIR and XDG_DATA_HOME (default ~/.local).

Options:
  --binary PATH   Linux cover-desktop executable (default: dist/cover-desktop-linux-amd64)
  --uninstall     Remove the desktop entry and icons; also the managed executable
  --keep-binary   With --uninstall, keep the managed executable
  -h, --help      Show this help

Environment:
  COVER_BIN_DIR       User executable directory (default: ~/.local/bin)
  COVER_DESKTOP_BIN   Default binary path override
  XDG_DATA_HOME       User data directory (default: ~/.local/share)
EOF
}

fail() { printf 'Error: %s\n' "$*" >&2; exit 1; }
desktop_quote() {
  local s=$1
  s=${s//\\/\\\\}
  s=${s//\"/\\\"}
  s=${s//\$/\\\$}
  s=${s//\`/\\\`}
  s=${s//%/%%}
  printf '\"%s\"' "$s"
}

script_dir=$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
repo_dir=$(CDPATH= cd -- "$script_dir/../.." && pwd)
data_home=${XDG_DATA_HOME:-$HOME/.local/share}
bin_dir=${COVER_BIN_DIR:-${XDG_BIN_HOME:-$HOME/.local/bin}}
source_bin=${COVER_DESKTOP_BIN:-$repo_dir/dist/cover-desktop-linux-amd64}
uninstall=0
keep_binary=0

while (($# > 0)); do
  case "$1" in
    --binary)
      (($# >= 2)) || fail "--binary needs a path"
      source_bin=$2
      shift 2
      ;;
    --uninstall) uninstall=1; shift ;;
    --keep-binary) keep_binary=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) fail "unknown argument: $1" ;;
  esac
done

[[ "$data_home" = /* ]] || fail "XDG_DATA_HOME must be an absolute path"
[[ "$bin_dir" = /* ]] || fail "COVER_BIN_DIR must be an absolute path"
nl=$'\n'
cr=$'\r'
[[ "$data_home" != *"$nl"* && "$data_home" != *"$cr"* ]] || fail "XDG_DATA_HOME contains a control character"
[[ "$bin_dir" != *"$nl"* && "$bin_dir" != *"$cr"* ]] || fail "COVER_BIN_DIR contains a control character"

desktop_file="$data_home/applications/cover-desktop.desktop"
icon_root="$data_home/icons/hicolor"
binary_dest="$bin_dir/cover-desktop"

refresh_caches() {
  if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "$data_home/applications" >/dev/null 2>&1 || true
  fi
  if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -q -t "$icon_root" >/dev/null 2>&1 || true
  fi
}

remove_managed_icons() {
  local src rel dst
  while IFS= read -r -d '' src; do
    rel=${src#"$script_dir/icons/hicolor/"}
    dst="$icon_root/$rel"
    rm -f -- "$dst"
  done < <(find "$script_dir/icons/hicolor" -type f -print0)
}

if ((uninstall)); then
  rm -f -- "$desktop_file"
  remove_managed_icons
  ((keep_binary)) || rm -f -- "$binary_dest"
  refresh_caches
  printf 'Cover Desktop desktop integration removed.\n'
  exit 0
fi

[[ -f "$source_bin" ]] || fail "executable not found: $source_bin (pass --binary PATH)"
mkdir -p -- "$bin_dir" "$data_home/applications"

tmp_files=()
cleanup() { for f in "${tmp_files[@]:-}"; do rm -f -- "$f"; done; }
trap cleanup EXIT

if [[ ! "$source_bin" -ef "$binary_dest" ]]; then
  tmp_bin="$bin_dir/.cover-desktop.installing.$$"
  tmp_files+=("$tmp_bin")
  cp -- "$source_bin" "$tmp_bin"
  chmod 0755 "$tmp_bin"
  mv -f -- "$tmp_bin" "$binary_dest"
else
  chmod 0755 "$binary_dest"
fi

while IFS= read -r -d '' src; do
  rel=${src#"$script_dir/icons/hicolor/"}
  dst="$icon_root/$rel"
  mkdir -p -- "$(dirname -- "$dst")"
  tmp_icon="$(mktemp "$icon_root/.cover-desktop.XXXXXX")"
  tmp_files+=("$tmp_icon")
  cp -- "$src" "$tmp_icon"
  chmod 0644 "$tmp_icon"
  mv -f -- "$tmp_icon" "$dst"
done < <(find "$script_dir/icons/hicolor" -type f -print0)

tmp_desktop=$(mktemp "$data_home/applications/.cover-desktop.XXXXXX")
tmp_files+=("$tmp_desktop")
exec_value=$(desktop_quote "$binary_dest")
while IFS= read -r line || [[ -n "$line" ]]; do
  if [[ "$line" == "Exec=cover-desktop" ]]; then
    printf 'Exec=%s\n' "$exec_value"
  else
    printf '%s\n' "$line"
  fi
done < "$script_dir/cover-desktop.desktop" > "$tmp_desktop"
chmod 0644 "$tmp_desktop"
mv -f -- "$tmp_desktop" "$desktop_file"
refresh_caches

printf 'Cover Desktop installed.\n'
printf '  executable:    %s\n' "$binary_dest"
printf '  desktop entry: %s\n' "$desktop_file"
printf '  icons:         %s\n' "$icon_root"
printf 'If your application menu does not show it immediately, log out and back in.\n'
