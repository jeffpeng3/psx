#!/bin/sh
# Render scripts/template.sh with the container's environment and start Caddy.
set -eu

TEMPLATE="${PSX_TEMPLATE:-/etc/psx/template.sh}"
OUT="${PSX_SCRIPT_OUT:-/srv/tui.sh}"
BIN_DIR="${PSX_BIN_DIR:-/srv/linux}"

normalize_url() {
  u="$1"
  case "$u" in
    http://*|https://*) ;;
    *) u="https://$u" ;;
  esac
  while [ "${u%/}" != "$u" ]; do
    u="${u%/}"
  done
  printf '%s' "$u"
}

# The template puts these values inside single quotes.
check_value() {
  name="$1"
  value="$2"
  case "$value" in
    *"'"*|*'
'*)
      echo "$name 不可包含單引號或換行" >&2
      exit 1
      ;;
  esac
}

url="$(normalize_url "${PSX_DOMAIN:-http://localhost:18080}")"
version="${PSX_VERSION:-dev}"

check_value PSX_VERSION "$version"
case "$version" in
  */*)
    echo "PSX_VERSION 不可包含斜線" >&2
    exit 1
    ;;
esac

check_value PSX_DOMAIN "$url"

sha_amd64=$(sha256sum "$BIN_DIR/amd64/psx" | awk '{print $1}')
sha_arm64=$(sha256sum "$BIN_DIR/arm64/psx" | awk '{print $1}')

PSX_TPL_VERSION="$version" \
PSX_TPL_URL="$url" \
PSX_TPL_SHA_AMD64="$sha_amd64" \
PSX_TPL_SHA_ARM64="$sha_arm64" \
awk '
BEGIN {
  n = 4
  keys[1] = "__PSX_VERSION__";       vals[1] = ENVIRON["PSX_TPL_VERSION"]
  keys[2] = "__PSX_URL__";           vals[2] = ENVIRON["PSX_TPL_URL"]
  keys[3] = "__PSX_SHA256_AMD64__";  vals[3] = ENVIRON["PSX_TPL_SHA_AMD64"]
  keys[4] = "__PSX_SHA256_ARM64__";  vals[4] = ENVIRON["PSX_TPL_SHA_ARM64"]
}
{
  line = $0
  for (k = 1; k <= n; k++) {
    out = ""
    while ((i = index(line, keys[k])) > 0) {
      out = out substr(line, 1, i - 1) vals[k]
      line = substr(line, i + length(keys[k]))
    }
    line = out line
  }
  print line
}' "$TEMPLATE" > "$OUT.tmp"

chmod 0644 "$OUT.tmp"
mv "$OUT.tmp" "$OUT"

exec caddy run --config /etc/caddy/Caddyfile --adapter caddyfile
