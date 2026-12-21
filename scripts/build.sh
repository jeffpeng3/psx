#!/bin/sh
# 建置 Linux amd64 與 arm64 執行檔，以 UPX 壓縮，產生 checksums.txt，
# 並準備 Docker build context 的 dist/linux。
set -eu

cd "$(dirname "$0")/.."

VERSION="${1:-${VERSION:-dev}}"
case "$VERSION" in
  ""|*[!0-9A-Za-z._-]*)
    echo "invalid version: $VERSION（只接受英數與 . _ -）" >&2
    exit 2
    ;;
esac
case "$VERSION" in
  [0-9A-Za-z]*) ;;
  *)
    echo "invalid version: $VERSION（必須以英數開頭）" >&2
    exit 2
    ;;
esac

UPX_BIN="${UPX_BIN:-upx}"
if ! command -v "$UPX_BIN" >/dev/null 2>&1; then
  echo "找不到 $UPX_BIN；請安裝 UPX 5.x 或設定 UPX_BIN 路徑" >&2
  exit 1
fi

mkdir -p dist/linux/amd64 dist/linux/arm64

for arch in amd64 arm64; do
  out="dist/psx_${VERSION}_linux_${arch}"
  echo "building $out" >&2
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
    -o "$out" ./cmd/psx
  echo "compressing $out with UPX" >&2
  "$UPX_BIN" -q --best --lzma "$out"
  cp "$out" "dist/linux/${arch}/psx"
  chmod 0755 "dist/linux/${arch}/psx"
done

(
  cd dist
  sha256sum "psx_${VERSION}_linux_amd64" "psx_${VERSION}_linux_arm64" > checksums.txt
)

echo "artifacts: dist/psx_${VERSION}_linux_amd64 dist/psx_${VERSION}_linux_arm64 dist/checksums.txt" >&2
