# syntax=docker/dockerfile:1
# 先執行 scripts/build.sh <version> 產生 dist/，再 docker build --build-arg VERSION=<version> .
# 最終映像只有 Caddy、預先建置的兩個 Linux 執行檔與啟動時渲染的 bootstrap 模板。

FROM caddy:2-alpine
ARG VERSION=dev
ENV PSX_VERSION=${VERSION}
ENV PSX_LISTEN=:18080

COPY --chmod=0755 dist/linux/amd64/psx /srv/linux/amd64/psx
COPY --chmod=0755 dist/linux/arm64/psx /srv/linux/arm64/psx
COPY --chmod=0644 scripts/template.sh /etc/psx/template.sh
COPY --chmod=0755 docker/entrypoint.sh /usr/local/bin/psx-entrypoint
COPY --chmod=0644 docker/Caddyfile /etc/caddy/Caddyfile

EXPOSE 18080
ENTRYPOINT ["/usr/local/bin/psx-entrypoint"]
