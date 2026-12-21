package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"

	"psx/internal/configfile"
	"psx/internal/tui"
)

var version = "dev"

func main() {
	var (
		server     = flag.String("server", "", "Pingvin Share X 伺服器網址")
		configPath = flag.String("config", "", "設定檔路徑（預設 ~/.config/psx/config.toml）")
		showVer    = flag.Bool("version", false, "顯示版本")
	)
	flag.Usage = usage
	flag.Parse()

	if *showVer {
		fmt.Println("psx", version)
		return
	}

	if flag.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "只能指定一個檔案或資料夾；要多選請直接開 TUI")
		os.Exit(2)
	}

	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		fmt.Fprintln(os.Stderr, "psx 需要互動終端機。請直接執行，或使用 curl ... | sh 的 bootstrap（腳本會接回 /dev/tty）。")
		os.Exit(1)
	}

	cfg, err := configfile.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "讀取設定檔失敗: %v\n", err)
		os.Exit(1)
	}

	url := firstNonEmpty(*server, os.Getenv("PSX_SERVER"), cfg.Server, "http://localhost:3000")

	fileArg := flag.Arg(0)
	if fileArg != "" {
		if _, err := os.Stat(fileArg); err != nil {
			fmt.Fprintf(os.Stderr, "找不到路徑 %s: %v\n", fileArg, err)
			os.Exit(1)
		}
	}

	program := tea.NewProgram(tui.New(url, fileArg))
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "psx 結束時發生錯誤: %v\n", err)
		os.Exit(1)
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func usage() {
	fmt.Fprintf(os.Stderr, `psx - Pingvin Share X 匿名上傳 TUI

用法:
  psx [選項] [檔案或資料夾]

選項:
  -server URL    伺服器網址（也可用 PSX_SERVER 或設定檔）
  -config PATH   設定檔路徑（預設 ~/.config/psx/config.toml）
  -version       顯示版本

伺服器需開啟 security.allowUnauthenticatedShares。
`)
}
