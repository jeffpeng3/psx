package tui

import (
	"context"
	"fmt"
	"time"

	"charm.land/bubbles/v2/progress"
	tea "charm.land/bubbletea/v2"

	"psx/internal/api"
)

type uploadModel struct {
	shareID   string
	files     []api.FileUpload
	total     int64
	chunkSize int64

	current  int
	fileSent int64
	sent     int64
	percent  float64
	speed    float64
	eta      time.Duration
	started  time.Time

	bar      progress.Model
	canceled bool
	err      string
}

func newUploadModel(shareID string, files []api.FileUpload, total, chunkSize int64, width int) uploadModel {
	bar := progress.New(progress.WithDefaultBlend())
	bar.SetWidth(barWidth(width))
	return uploadModel{
		shareID:   shareID,
		files:     files,
		total:     total,
		chunkSize: chunkSize,
		started:   time.Now(),
		bar:       bar,
	}
}

func barWidth(width int) int {
	w := width - 8
	if w < 20 {
		w = 20
	}
	if w > 60 {
		w = 60
	}
	return w
}

func (u *uploadModel) setWidth(width int) {
	u.bar.SetWidth(barWidth(width))
}

func (u *uploadModel) updateProgress(p progressMsg) {
	sent := p.totalSent
	if sent < u.sent {
		sent = u.sent
	}
	u.sent = sent
	if p.index >= 0 && p.index < len(u.files) {
		u.current = p.index
	}
	u.fileSent = p.fileSent

	if u.total > 0 {
		u.percent = float64(sent) / float64(u.total) * 100
	} else {
		u.percent = 100
	}
	if u.percent > 100 {
		u.percent = 100
	}

	elapsed := time.Since(u.started).Seconds()
	if elapsed > 0.2 && sent > 0 {
		u.speed = float64(sent) / elapsed
		if u.speed > 0 {
			u.eta = time.Duration(float64(u.total-sent)/u.speed) * time.Second
		}
	}
}

func (u uploadModel) fileName() string {
	if u.current >= 0 && u.current < len(u.files) {
		return u.files[u.current].Name
	}
	return ""
}

func (u uploadModel) filePercent() float64 {
	if u.current < 0 || u.current >= len(u.files) {
		return 0
	}
	size := u.files[u.current].Size
	if size <= 0 {
		return 100
	}
	p := float64(u.fileSent) / float64(size) * 100
	if p > 100 {
		p = 100
	}
	return p
}

func (u uploadModel) view(width int) string {
	var b []string
	title := "上傳中"
	if len(u.files) > 1 {
		title = fmt.Sprintf("上傳中 (%d/%d)", u.current+1, len(u.files))
	}
	b = append(b, titleStyle.Render(title))
	b = append(b, subtitleStyle.Render(truncate(u.fileName(), width-4)))
	b = append(b, "")
	b = append(b, u.bar.ViewAs(u.percent/100))
	b = append(b, "")
	b = append(b, fmt.Sprintf("%.1f%%   %s / %s", u.percent, humanBytes(u.sent), humanBytes(u.total)))
	b = append(b, dimStyle.Render(fmt.Sprintf("速度 %s  ·  剩餘 %s", humanSpeed(u.speed), humanETA(u.eta))))
	if len(u.files) > 1 {
		b = append(b, dimStyle.Render(fmt.Sprintf("目前檔案 %.1f%%", u.filePercent())))
	}
	b = append(b, "")

	if u.canceled {
		b = append(b, warnStyle.Render("正在取消上傳…"))
	} else {
		b = append(b, dimStyle.Render("Esc 取消上傳"))
	}
	return joinLines(b)
}

func uploadCmd(ctx context.Context, client *api.Client, up uploadModel, ch chan progressMsg) tea.Cmd {
	return func() tea.Msg {
		defer close(ch)

		err := client.UploadFiles(ctx, up.shareID, up.files, up.chunkSize, func(p api.FilesProgress) {
			select {
			case ch <- progressMsg{index: p.Index, fileSent: p.FileSent, totalSent: p.TotalSent}:
			default:
			}
		})
		if err != nil {
			return uploadDoneMsg{err: err}
		}

		completeCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := client.CompleteShare(completeCtx, up.shareID); err != nil {
			return uploadDoneMsg{err: err}
		}
		return uploadDoneMsg{}
	}
}

func waitProgress(ch chan progressMsg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}
