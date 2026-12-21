package tui

import (
	"encoding/base64"
	"fmt"
	"os"
)

type doneModel struct {
	link      string
	shareID   string
	fileSize  int64
	fileCount int
	canceled  bool
	err       error
	copied    bool
}

func copyOSC52(s string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(s))
	_, err := fmt.Fprintf(os.Stdout, "\x1b]52;c;%s\x07", encoded)
	return err
}

func (d doneModel) view(width int) string {
	var b []string

	switch {
	case d.canceled:
		b = append(b, warnStyle.Render("已取消上傳"))
		b = append(b, "")
		b = append(b, dimStyle.Render(wrapText("匿名分享無法手動刪除，未完成的草稿會由伺服器在約一天後自動清除。", width-2)))
	case d.err != nil:
		b = append(b, errorStyle.Render("上傳失敗"))
		b = append(b, "")
		b = append(b, wrapText(d.err.Error(), width-2))
		if d.shareID != "" {
			b = append(b, "")
			b = append(b, dimStyle.Render("分享 id: "+d.shareID))
		}
	default:
		b = append(b, successStyle.Render("分享已建立"))
		b = append(b, "")
		b = append(b, valueStyle.Render(d.link))
		b = append(b, "")
		sizeLine := fmt.Sprintf("檔案大小 %s", humanBytes(d.fileSize))
		if d.fileCount > 1 {
			sizeLine = fmt.Sprintf("%d 個檔案  ·  %s", d.fileCount, humanBytes(d.fileSize))
		}
		b = append(b, dimStyle.Render(sizeLine))
		b = append(b, warnStyle.Render(wrapText("匿名分享無法手動刪除，到期後由伺服器自動清除。", width-2)))
		b = append(b, "")
		if d.copied {
			b = append(b, successStyle.Render("已複製到剪貼簿"))
		} else {
			b = append(b, dimStyle.Render("按 c 複製連結"))
		}
	}

	b = append(b, "")
	b = append(b, dimStyle.Render("q 離開"))
	return joinLines(b)
}
