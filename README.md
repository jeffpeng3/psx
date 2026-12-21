# psx

[Pingvin Share X](https://github.com/smp46/pingvin-share-x) 的匿名上傳 TUI，只考慮 Linux（amd64 / arm64），單一靜態執行檔。

## 功能

- 自訂檔案瀏覽器：可選多個檔案與資料夾，資料夾會遞迴上傳並保留相對路徑
- 支援滑鼠：單擊移動游標、雙擊進入或選取、滾輪捲動、點欄位與按鈕
- 匿名分享，不需登入；伺服器需開啟 `security.allowUnauthenticatedShares`
- 自訂分享 ID，例如 `<appUrl>/s/my-share`
- 到期時間：數量加單位（分鐘、小時、天、週、個月、年）；留空使用伺服器 `share.defaultExpiration`；伺服器 `maxExpiration` 為 0 時可選永久
- 密碼（至少 3 個字元）、訪問次數上限（`maxViews`）、名稱、描述
- 分塊上傳，顯示進度、速度、ETA，Esc 可取消
- 支援一般反向代理上傳與 S3 presigned 直傳
- 完成頁顯示連結，按 `c` 以 OSC 52 複製（SSH、tmux 可用）
- 自動檢查 `share.maxSize`、`share.chunkSize`、`share.defaultExpiration` 等公開設定

## 伺服器需求

伺服器需開啟匿名上傳，例如在 `config.yaml`：

```yaml
security:
  allowUnauthenticatedShares: "true"
```

或在管理介面開啟。沒開的話 TUI 會在連線時直接告知。

## 用法

```sh
psx [選項] [檔案]
```

| 選項 | 說明 |
|---|---|
| `--server URL` | 伺服器網址，例如 `https://share.example.com` |
| `--config PATH` | 設定檔，預設 `~/.config/psx/config.toml` |
| `--version` | 顯示版本 |

伺服器網址的優先順序：`--server` > `PSX_SERVER` > 設定檔 > `http://localhost:3000`。

設定檔：

```toml
server = "https://share.example.com"
```

不帶檔案參數時會先進檔案瀏覽器；帶檔案路徑則直接進分享選項，帶資料夾路徑會預先標記該資料夾。流程為：

1. 連線並讀取 `/api/configs`
2. 用瀏覽器選取檔案與資料夾
3. 分享選項
4. 上傳進度
5. 完成頁

### 選檔頁

| 按鍵 | 動作 |
|---|---|
| `↑` `↓` 或 `k` `j` | 移動游標 |
| `Space` | 標記或取消標記游標所在的檔案或資料夾 |
| `Enter` | 游標在資料夾時進入；在檔案時標記或取消標記 |
| `→` 或 `l` | 進入游標所在的資料夾 |
| `←`、`h` 或 `Backspace` | 回上一層 |
| `.` | 顯示或隱藏以 `.` 開頭的項目 |
| `~` | 跳到 home |
| `Tab` | 帶著已標記項目前往分享選項；沒標記任何東西時使用游標所在項目 |
| `Esc` | 清除所有標記 |
| `PgUp` `PgDn` `Home` `End` | 捲動清單 |

滑鼠：單擊列移動游標，500 ms 內雙擊同一列等於 `Enter`，滾輪捲動，點「下一步」按鈕前進。

### 選項頁

`Tab` 或 `↑` `↓` 切換欄位，`←` `→` 換期限單位，`Space` 切換永久，`Ctrl+G` 重新產生連結 ID，`Enter` 前往下一欄或開始，`Esc` 返回。期限欄位預設留空，送出時使用伺服器的 `share.defaultExpiration`，輸入框的 placeholder 會顯示預設值。滑鼠可點欄位聚焦，點「開始上傳」送出。

## Docker（Caddy 內建分發）

對外只有一個網域：Pingvin Share X 維持在 `https://share.example.com`，由 nginx 把 `/tui` 與 `/tui/linux/*` 以 path proxy 轉給這個容器。script 裡的 API server 與執行檔下載來源都 bake 成同一個 `PSX_DOMAIN`，不需要兩個網域或 `sub_filter`。

映像內含 Linux amd64 與 arm64 兩個 UPX 壓縮執行檔、`scripts/template.sh` 與 Caddy。容器啟動時 entrypoint 會讀取環境變數、計算兩個執行檔的 SHA-256，把模板渲染成 `/srv/tui.sh`，再啟動 Caddy。

### 使用 GHCR 映像與 Compose

```sh
cp .env.example .env
# 編輯 .env 的 PSX_DOMAIN
docker compose up -d
```

`compose.yaml` 會拉 `ghcr.io/jeffpeng3/psx:${PSX_VERSION:-latest}`，只綁定 `127.0.0.1:18080`，並把 `.env` 的 `PSX_DOMAIN` 傳進容器。`PSX_VERSION` 可選，用來固定映像 tag；不設定時用 `latest`，script 的 cache key 仍使用映像內建版本。

不使用 Compose 也可以：

```sh
docker run -d --name psx-bootstrap -p 127.0.0.1:18080:18080 \
  -e PSX_DOMAIN=https://share.example.com \
  ghcr.io/jeffpeng3/psx:0.2.3
```

nginx 在同一個 `share.example.com` server 區塊加上（其餘路徑維持原本轉到 Pingvin Share X 的設定）：

```nginx
location = /tui          { proxy_pass http://127.0.0.1:18080; }
location = /tui/         { proxy_pass http://127.0.0.1:18080; }
location = /tui.sh       { proxy_pass http://127.0.0.1:18080; }
location ^~ /tui/linux/  { proxy_pass http://127.0.0.1:18080; }
```

`proxy_pass` 不要加結尾斜線，讓 Caddy 收到原始 `/tui...` 路徑。客戶端執行：

```sh
curl -fsSL https://share.example.com/tui | sh
curl -fsSL https://share.example.com/tui | sh -s -- ./big.bin
```

| 路徑 | 內容 |
|---|---|
| `/tui`、`/tui/`、`/tui.sh` | 啟動時渲染的 shell script，`text/x-shellscript` |
| `/tui/linux/amd64` | Linux x86-64 執行檔 |
| `/tui/linux/arm64` | Linux arm64 執行檔 |
| 其他 | 404 |

容器環境變數：

| 變數 | 預設 | 說明 |
|---|---|---|
| `PSX_DOMAIN` | `http://localhost:18080` | 唯一對外網址；只寫網域時自動補 `https://`。bake 進 script 同時作為預設 API server 與下載來源 |
| `PSX_VERSION` | 建置時的 `VERSION` | bake 進 script 的版本與 cache key；映像的 `--version` 由 build arg `VERSION` 決定 |
| `PSX_LISTEN` | `:18080` | Caddy 監聽位址；共用 network namespace 或 port 衝突時可覆蓋 |

entrypoint 啟動時只渲染一次；改環境變數後要重建容器才會更新 script。script 產生後會：

1. 偵測 Linux 與 `uname -m`，只接受 amd64 與 arm64。
2. 從 `<PSX_DOMAIN>/tui/linux/<arch>` 下載執行檔到 `~/.cache/psx/psx-<version>-<arch>-<sha256>`，用 bake 進 script 的 SHA-256 驗證。
3. 若沒給 `--server`，自動加上 `--server` 與同一個 bake 網址，再用 `/dev/tty` 啟動 TUI。

script 內只保留一個 `PSX_SERVER`，同時作為 API server 與下載來源。客戶端執行時可用環境變數 `PSX_SERVER` 同時覆蓋兩者；明確的 `--server` 只覆蓋 API server。

### 與 Pingvin Share X 共用 network namespace

映像內的 Caddy 預設監聽 `18080`，避開 Pingvin Share X 使用的 `8080`。若採 `network_mode: service:pingvin-share`：

```yaml
  psx-bootstrap:
    image: ghcr.io/jeffpeng3/psx:latest
    restart: unless-stopped
    network_mode: service:pingvin-share
    environment:
      PSX_DOMAIN: https://share.example.com
```

nginx 直接轉到 Pingvin 容器的 `docker_lan` IP 與 port `18080`：

```nginx
location = /tui          { proxy_pass http://10.1.4.204:18080; }
location = /tui/         { proxy_pass http://10.1.4.204:18080; }
location = /tui.sh       { proxy_pass http://10.1.4.204:18080; }
location ^~ /tui/linux/  { proxy_pass http://10.1.4.204:18080; }
```

需要換 port 時設定 `PSX_LISTEN`，例如 `-e PSX_LISTEN=:19090`。

### 本機建置

先建置 ELF，再打包映像（Dockerfile 不安裝 Go，只複製 `dist/linux` 的執行檔）：

```sh
sh scripts/build.sh 0.2.3
docker build --build-arg VERSION=0.2.3 -t ghcr.io/jeffpeng3/psx:0.2.3 .
PSX_VERSION=0.2.3 docker compose up -d
```

本機建置的映像直接使用 `ghcr.io/jeffpeng3/psx:<version>` 這個名稱，Compose 就不需要另外 pull。

## 自動建置與發佈

`.github/workflows/release.yml` 在 push `v*` tag 或手動觸發 `workflow_dispatch` 時執行：

1. `prepare`：解析版本（去掉開頭的 `v`）。
2. `build-elf`：跑 `go test ./...`、安裝固定版本的 UPX 5.3.1、執行 `scripts/build.sh` 產生 Linux amd64/arm64 ELF 與 `checksums.txt`。ELF 用 `upx --best --lzma` 壓縮後才上傳 artifact 與 Release。
3. `docker`：下載 ELF artifact 到 `dist/`，用 buildx 建置 `linux/amd64` 與 `linux/arm64` 映像，推送 `ghcr.io/jeffpeng3/psx:<version>` 與 `:latest`。

發佈方式：

```sh
git tag v0.2.3
git push origin v0.2.3
```

也可以在 GitHub Actions 頁面手動執行 `Release` workflow 並輸入版本（不含 `v`）。workflow 使用 `GITHUB_TOKEN` 的 `contents: write` 與 `packages: write` 權限；若 GHCR package 要讓別人免登入 pull，第一次推送後要在 GitHub package 設定把 visibility 改成 public。

## 不用 Docker：GitHub release 與 install.sh

`scripts/install.sh` 會偵測架構、從 `jeffpeng3/psx` 的 GitHub Release 下載對應執行檔到 `~/.cache/psx`、驗證 `checksums.txt`，再用 `/dev/tty` 啟動 TUI。

```sh
curl -fsSL https://your.host/install.sh | sh
curl -fsSL https://your.host/install.sh | sh -s -- --server https://share.example.com
curl -fsSL https://your.host/install.sh | sh -s -- --server https://share.example.com ./big.bin
```

### 由 install.sh 的網域自動帶入 server

`curl ... | sh` 沒有辦法從管線取得自己被下載的 URL，所以讓提供腳本的伺服器在輸出時替換 `__PSX_SERVER__` 佔位符。腳本偵測到替換後的網址就會自動加上 `--server`，TUI 啟動後直接連線進選檔頁；命令列有明確給 `--server` 或 `PSX_SERVER` 時以明確的優先。沒被替換時佔位符會被忽略，回到一般連線畫面。

nginx 範例：

```nginx
location = /install.sh {
    proxy_pass https://raw.githubusercontent.com/jeffpeng3/psx/main/scripts/install.sh;
    sub_filter_types text/plain;
    sub_filter_once on;
    sub_filter '__PSX_SERVER__' '$scheme://$http_host';
}
location = / {
    return 302 /install.sh;
}
```

這樣使用者只需執行 `curl -fsSL https://share.example.com | sh`，就會自動連到 `https://share.example.com`。

可用環境變數：`PSX_REPO`、`PSX_VERSION`（預設 `latest`）、`PSX_RELEASE_BASE`（鏡像或本機測試用）。

## 建置

需要 Go 1.27.4 以上與 UPX 5.x。CI 使用固定版本 UPX 5.3.1。

```sh
scripts/build.sh 0.2.3
# 或 mise exec -- scripts/build.sh 0.2.3
# 指定 UPX 路徑：UPX_BIN=/path/to/upx scripts/build.sh 0.2.3
```

流程是 `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=..."`，再用 `upx -q --best --lzma` 壓縮，最後產出 `dist/psx_0.2.3_linux_amd64`、`dist/psx_0.2.3_linux_arm64`、`dist/checksums.txt`，以及 Docker 用的 `dist/linux/{amd64,arm64}/psx`。CI 就是用同一支腳本建置與壓縮 ELF；checksums.txt 算的是壓縮後的檔案。

## 測試

```sh
go test ./...
```

整合測試需要一台開啟匿名上傳的 Pingvin Share X：

```sh
PSX_TEST_SERVER=http://localhost:3100 go test ./internal/api -run Integration -v
```

整合測試會建立含密碼與 `maxViews = 1` 的分享、上傳並完整下載比對內容，同時確認重複 ID、錯誤密碼、第二次訪問與匿名刪除都會被伺服器拒絕。

## 限制

- 匿名分享建立後無法手動刪除或過期，伺服器會拒絕。未完成的草稿由伺服器排程清除（約一天內），已完成的分享到期後依 `share.fileRetentionPeriod` 清除。
- 只支援匿名上傳，沒有登入、OIDC / LDAP、reverse share。
- 資料夾上傳會跳過符號連結，空資料夾不會保留。直接選取不同目錄下同名檔案會被拒絕，請改選資料夾。
- 匿名分享完成後，完成頁點連結或按 `c` 可複製。
- 只提供 Linux amd64 與 arm64。
- 上傳過程中取消後仍會在伺服器留下未完成草稿，直到排程清除。
- 執行檔以 UPX 壓縮，啟動時在記憶體解壓；嚴格禁止可執行記憶體映射或 noexec 的環境可能無法執行，部分防毒或掃描器也可能標記為 packed binary。

## 專案結構

```text
cmd/psx/                    進入點、參數、TTY 檢查
internal/api/               configs、分享建立、分塊上傳、S3 直傳
internal/tui/               Bubble Tea 畫面與表單驗證
internal/configfile/        ~/.config/psx/config.toml
scripts/template.sh         Docker 映像用的 bootstrap 模板
scripts/install.sh          GitHub release 版 curl | sh bootstrap
scripts/build.sh            建置雙架構 ELF 與 checksums
compose.yaml                GHCR 映像部署用 Compose
.env.example                Compose 環境變數範例
Dockerfile                  預先建置的雙架構執行檔 + Caddy 映像
docker/entrypoint.sh        啟動時渲染 template 並啟動 Caddy
docker/Caddyfile            /tui 與各平台執行檔路由
.github/workflows/release.yml  建置 ELF、發 Release、推送 GHCR 映像
```
