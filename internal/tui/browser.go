package tui

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type browserEntry struct {
	Name      string
	Path      string
	IsDir     bool
	IsSymlink bool
	Size      int64
}

type dirReadMsg struct {
	path    string
	entries []browserEntry
	err     error
}

type browserModel struct {
	cwd        string
	entries    []browserEntry
	cursor     int
	offset     int
	selected   map[string]bool
	showHidden bool
	width      int
	height     int
	loading    bool
	err        string

	lastClick      time.Time
	lastClickIndex int
}

func newBrowserModel(cwd string, width, height int) browserModel {
	return browserModel{
		cwd:            cwd,
		selected:       map[string]bool{},
		width:          width,
		height:         height,
		lastClickIndex: -1,
	}
}

func (b browserModel) initCmd() tea.Cmd {
	return readDirCmd(b.cwd, b.showHidden)
}

func (b *browserModel) setSize(width, height int) {
	b.width, b.height = width, height
	b.ensureVisible()
}

func (b browserModel) nextButtonY() int {
	return contentTop + 4 + b.visibleRows() + 2
}

func (b browserModel) visibleRows() int {
	rows := b.height - 13
	if rows < 3 {
		rows = 3
	}
	return rows
}

func readDirCmd(path string, showHidden bool) tea.Cmd {
	return func() tea.Msg {
		entries, err := readEntries(path, showHidden)
		return dirReadMsg{path: path, entries: entries, err: err}
	}
}

func readEntries(path string, showHidden bool) ([]browserEntry, error) {
	dirents, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	out := make([]browserEntry, 0, len(dirents))
	for _, d := range dirents {
		name := d.Name()
		if !showHidden && isHiddenName(name) {
			continue
		}
		info, err := d.Info()
		if err != nil {
			continue
		}
		full := filepath.Join(path, name)
		isLink := d.Type()&fs.ModeSymlink != 0
		isDir := d.IsDir()
		if isLink {
			if st, err := os.Stat(full); err == nil {
				isDir = st.IsDir()
			}
		}
		size := info.Size()
		if isDir {
			size = 0
		}
		out = append(out, browserEntry{
			Name:      name,
			Path:      full,
			IsDir:     isDir,
			IsSymlink: isLink,
			Size:      size,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (b *browserModel) applyDirRead(msg dirReadMsg) {
	if msg.path != b.cwd {
		return
	}
	b.loading = false
	if msg.err != nil {
		b.err = fmt.Sprintf("讀取目錄失敗: %v", msg.err)
		b.entries = nil
		return
	}
	b.entries = msg.entries
	if b.cursor >= len(b.entries) {
		b.cursor = max(0, len(b.entries)-1)
	}
	b.ensureVisible()
}

func (b *browserModel) ensureVisible() {
	if len(b.entries) == 0 {
		b.cursor, b.offset = 0, 0
		return
	}
	if b.cursor >= len(b.entries) {
		b.cursor = len(b.entries) - 1
	}
	if b.cursor < 0 {
		b.cursor = 0
	}
	rows := b.visibleRows()
	if b.cursor < b.offset {
		b.offset = b.cursor
	}
	if b.cursor >= b.offset+rows {
		b.offset = b.cursor - rows + 1
	}
	if b.offset < 0 {
		b.offset = 0
	}
	maxOffset := len(b.entries) - rows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if b.offset > maxOffset {
		b.offset = maxOffset
	}
}

func (b *browserModel) move(delta int) {
	b.cursor += delta
	b.ensureVisible()
}

func (b *browserModel) highlighted() *browserEntry {
	if b.cursor < 0 || b.cursor >= len(b.entries) {
		return nil
	}
	return &b.entries[b.cursor]
}

func (b *browserModel) enter(path string) tea.Cmd {
	b.cwd = path
	b.entries = nil
	b.cursor, b.offset = 0, 0
	b.err = ""
	b.loading = true
	return readDirCmd(path, b.showHidden)
}

func (b *browserModel) parent() tea.Cmd {
	parent := filepath.Dir(b.cwd)
	if parent == b.cwd {
		return nil
	}
	return b.enter(parent)
}

func (b *browserModel) toggleMark() {
	e := b.highlighted()
	if e == nil {
		return
	}
	if b.selected[e.Path] {
		delete(b.selected, e.Path)
	} else {
		b.selected[e.Path] = true
	}
	b.err = ""
}

func (b *browserModel) selectedPaths() []string {
	paths := make([]string, 0, len(b.selected))
	for p := range b.selected {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

func (b *browserModel) clickRow(index int) (activate bool) {
	if index < 0 || index >= len(b.entries) {
		return false
	}
	now := time.Now()
	b.cursor = index
	b.ensureVisible()
	if index == b.lastClickIndex && now.Sub(b.lastClick) < 500*time.Millisecond {
		b.lastClick = time.Time{}
		b.lastClickIndex = -1
		return true
	}
	b.lastClick = now
	b.lastClickIndex = index
	return false
}

func (b browserModel) view() string {
	var lines []string
	lines = append(lines, titleStyle.Render("選擇要上傳的檔案或資料夾"))
	lines = append(lines, subtitleStyle.Render("目前目錄"))
	lines = append(lines, valueStyle.Render(b.cwd))
	lines = append(lines, "")

	rows := b.visibleRows()
	if b.loading {
		lines = append(lines, dimStyle.Render("讀取目錄中…"))
		for i := 1; i < rows; i++ {
			lines = append(lines, "")
		}
	} else if len(b.entries) == 0 {
		lines = append(lines, dimStyle.Render("這個目錄沒有項目"))
		for i := 1; i < rows; i++ {
			lines = append(lines, "")
		}
	} else {
		nameWidth := b.width - 28
		if nameWidth < 16 {
			nameWidth = 16
		}
		end := minInt(b.offset+rows, len(b.entries))
		for i := b.offset; i < end; i++ {
			lines = append(lines, b.entryLine(b.entries[i], i == b.cursor, nameWidth))
		}
		for i := end - b.offset; i < rows; i++ {
			lines = append(lines, "")
		}
	}

	lines = append(lines, "")
	selectedLine := fmt.Sprintf("已選 %d 項", len(b.selected))
	if len(b.selected) > 0 {
		selectedLine += "  ·  Tab 下一步"
	}
	lines = append(lines, successStyle.Render(selectedLine))
	if b.loading {
		lines = append(lines, buttonBlurStyle.Render("下一步"))
	} else if len(b.selected) > 0 {
		lines = append(lines, buttonStyle.Render("下一步"))
	} else {
		lines = append(lines, buttonBlurStyle.Render("下一步"))
	}
	lines = append(lines, "")
	if b.err != "" {
		lines = append(lines, errorStyle.Render(wrapText(b.err, b.width-2)))
	}
	return joinLines(lines)
}

func (b browserModel) entryLine(e browserEntry, isCursor bool, nameWidth int) string {
	prefix := "  "
	if isCursor {
		prefix = "> "
	}
	mark := "[ ]"
	if b.selected[e.Path] {
		mark = "[x]"
	}
	name := e.Name
	if e.IsDir {
		name += "/"
	}
	name = truncate(name, nameWidth)

	var styledName string
	switch {
	case e.IsDir:
		styledName = focusLabelStyle.Render(name)
	case e.IsSymlink:
		styledName = dimStyle.Render(name)
	default:
		styledName = name
	}
	if isCursor {
		styledName = lipgloss.NewStyle().Bold(true).Underline(true).Render(name)
		if e.IsDir {
			styledName = lipgloss.NewStyle().Bold(true).Underline(true).Foreground(lipgloss.Color("81")).Render(name)
		}
	}

	size := ""
	if !e.IsDir {
		size = humanBytes(e.Size)
	}
	line := prefix + mark + " " + styledName
	if size != "" {
		pad := nameWidth - lipgloss.Width(name) + 2
		if pad < 1 {
			pad = 1
		}
		line += strings.Repeat(" ", pad) + dimStyle.Render(size)
	}
	return line
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
