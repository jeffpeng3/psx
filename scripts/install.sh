#!/bin/sh
# psx bootstrap: 下載對應 Linux 架構的執行檔並啟動 TUI。
#
# 用法:
#   sh scripts/install.sh
#   curl -fsSL https://share.example.com/install.sh | sh -s -- --server https://share.example.com
#   curl -fsSL https://share.example.com/install.sh | sh -s -- --server https://share.example.com /path/to/file
#
# 預設使用 jeffpeng3/psx 的 GitHub Release，可用 PSX_REPO 覆蓋（owner/name）。
set -eu

REPO="${PSX_REPO:-jeffpeng3/psx}"
TAG="${PSX_VERSION:-latest}"

# 提供 install.sh 的伺服器可以把 __PSX_SERVER__ 換成自己的網址，例如 nginx:
#   sub_filter '__PSX_SERVER__' '$scheme://$http_host';
# 沒被替換時就交給 psx 自己用 --server、PSX_SERVER 或設定檔決定。
DEFAULT_SERVER="${PSX_SERVER:-__PSX_SERVER__}"
# 只接受 http(s)，讓沒被替換的佔位符自然失效。
case "$DEFAULT_SERVER" in
  http://*|https://*) ;;
  *) DEFAULT_SERVER="" ;;
esac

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

if [ "$TAG" = "latest" ] && [ -z "${PSX_RELEASE_BASE:-}" ]; then
  TAG=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest" | sed 's#.*/tag/##')
  if [ -z "$TAG" ] || [ "$TAG" = "latest" ]; then
    echo "無法取得最新版本，請設定 PSX_VERSION" >&2
    exit 1
  fi
fi

VERSION="${TAG#v}"
ASSET="psx_${VERSION}_linux_${arch}"
RELEASE_BASE="${PSX_RELEASE_BASE:-https://github.com/$REPO/releases/download/$TAG}"
RELEASE_BASE="${RELEASE_BASE%/}"

CACHE_DIR="${XDG_CACHE_HOME:-$HOME/.cache}/psx"
BIN="$CACHE_DIR/psx-${VERSION}-${arch}"

if [ ! -x "$BIN" ]; then
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT HUP INT TERM

  echo "下載 psx $VERSION ($arch)…" >&2
  curl -fsSL "$RELEASE_BASE/$ASSET" -o "$tmp/$ASSET"
  curl -fsSL "$RELEASE_BASE/checksums.txt" -o "$tmp/checksums.txt"

  if ! (cd "$tmp" && grep -E "[ *]${ASSET}\$" checksums.txt | sha256sum -c - >/dev/null); then
    echo "checksum 驗證失敗: $ASSET" >&2
    exit 1
  fi

  chmod +x "$tmp/$ASSET"
  mkdir -p "$CACHE_DIR"
  if mv "$tmp/$ASSET" "$BIN" 2>/dev/null; then
    :
  else
    # /tmp 與 cache 可能在不同檔案系統
    cp "$tmp/$ASSET" "$BIN.part"
    chmod +x "$BIN.part"
    mv "$BIN.part" "$BIN"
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
