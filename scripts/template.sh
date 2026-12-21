#!/bin/sh
# psx bootstrap template. The Docker entrypoint replaces the PLACEHOLDER_* tokens
# at container start. Do not edit the generated /srv/tui.sh.
set -eu

PSX_VERSION='__PSX_VERSION__'
# 同一個對外網址：API server 與 /tui/linux/<arch> 下載來源都由 nginx path proxy 轉送。
DEFAULT_SERVER="${PSX_SERVER:-__PSX_URL__}"
DEFAULT_BASE="${PSX_DOWNLOAD_BASE:-__PSX_URL__}"
SHA256_AMD64='__PSX_SHA256_AMD64__'
SHA256_ARM64='__PSX_SHA256_ARM64__'

case "$(uname -s)" in
  Linux) ;;
  *)
    echo "psx bootstrap 只支援 Linux，收到 $(uname -s)" >&2
    exit 1
    ;;
esac

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *)
    echo "不支援的架構: $(uname -m)（只提供 amd64 與 arm64）" >&2
    exit 1
    ;;
esac

case "$arch" in
  amd64) sha="$SHA256_AMD64" ;;
  arm64) sha="$SHA256_ARM64" ;;
esac

CACHE_DIR="${XDG_CACHE_HOME:-$HOME/.cache}/psx"
BIN="$CACHE_DIR/psx-${PSX_VERSION}-${arch}-${sha}"

if [ ! -x "$BIN" ]; then
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT HUP INT TERM

  url="${DEFAULT_BASE%/}/tui/linux/$arch"
  echo "下載 psx $PSX_VERSION ($arch)…" >&2
  curl -fsSL "$url" -o "$tmp/psx"

  if ! printf '%s  %s\n' "$sha" "$tmp/psx" | sha256sum -c - >/dev/null 2>&1; then
    echo "checksum 驗證失敗: $url" >&2
    exit 1
  fi

  chmod 0755 "$tmp/psx"
  mkdir -p "$CACHE_DIR"
  if mv "$tmp/psx" "$BIN" 2>/dev/null; then
    :
  else
    # /tmp 與 cache 可能在不同檔案系統
    cp "$tmp/psx" "$BIN.part.$$"
    chmod 0755 "$BIN.part.$$"
    mv "$BIN.part.$$" "$BIN"
  fi
  rm -rf "$tmp"
  trap - EXIT HUP INT TERM
fi

if [ -n "$DEFAULT_SERVER" ]; then
  has_server=0
  for arg in "$@"; do
    case "$arg" in
      --server|--server=*|-server|-server=*) has_server=1 ;;
    esac
  done
  if [ "$has_server" -eq 0 ]; then
    set -- --server "$DEFAULT_SERVER" "$@"
  fi
fi

# curl | sh 會讓 stdin 變成管線，TUI 需要真正的終端機。
exec "$BIN" "$@" </dev/tty
