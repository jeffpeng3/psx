package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"psx/internal/api"
)

type Screen int

const (
	screenConnect Screen = iota
	screenBrowser
	screenOptions
	screenUpload
	screenDone
)

const (
	// The full view is header + blank + content + blank + footer, so content
	// starts at terminal row 2.
	contentTop        = 2
	browserEntriesTop = contentTop + 4
	doneLinkY         = contentTop + 2
)

type configsLoadedMsg struct {
	client *api.Client
	cfg    *api.PublicConfig
}

type configsErrMsg struct{ err error }

type idTakenMsg struct{ id string }

type createErrMsg struct{ err error }

type shareCreatedMsg struct{ id string }

type progressMsg struct {
	index     int
	fileSent  int64
	totalSent int64
}

type uploadDoneMsg struct{ err error }

// Model is the root Bubble Tea model.
type Model struct {
	screen        Screen
	width, height int
	client        *api.Client
	cfg           *api.PublicConfig

	startDir string
	fileArg  string

	connect connectModel
	browser browserModel
	options optionsModel
	upload  uploadModel
	done    doneModel

	loading bool

	progressCh   chan progressMsg
	uploadCancel context.CancelFunc
}

// New builds the initial model.
func New(server, fileArg string) Model {
	m := Model{
		screen:   screenConnect,
		width:    80,
		height:   24,
		startDir: workingDir(),
		loading:  strings.TrimSpace(server) != "",
	}
	m.connect = newConnectModel(server, m.width)

	if fileArg != "" {
		if abs, err := filepath.Abs(fileArg); err == nil {
			m.fileArg = abs
			m.startDir = filepath.Dir(abs)
		}
	}
	return m
}

func workingDir() string {
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return homeDir()
}

func homeDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "."
}

func (m Model) Init() tea.Cmd {
	if m.loading {
		return tea.Batch(m.connect.input.Focus(), fetchConfigsCmd(strings.TrimSpace(m.connect.input.Value())))
	}
	return m.connect.input.Focus()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.connect.setWidth(m.width)
		m.browser.setSize(m.width, m.height)
		m.options.setWidth(m.width)
		m.upload.setWidth(m.width)
		return m, nil

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			if m.uploadCancel != nil {
				m.uploadCancel()
			}
			return m, tea.Quit
		}

		switch m.screen {
		case screenConnect:
			if m.loading {
				return m, nil
			}
			if msg.String() == "enter" {
				return m.startConnect()
			}
			m.connect.err = ""
			var cmd tea.Cmd
			m.connect.input, cmd = m.connect.input.Update(msg)
			return m, cmd

		case screenBrowser:
			return m.updateBrowser(msg)

		case screenOptions:
			if m.loading {
				return m, nil
			}
			return m.updateOptions(msg)

		case screenUpload:
			if msg.String() == "esc" && !m.upload.canceled {
				m.upload.canceled = true
				if m.uploadCancel != nil {
					m.uploadCancel()
				}
			}
			return m, nil

		case screenDone:
			return m.updateDone(msg)
		}
		return m, nil

	case tea.MouseClickMsg:
		return m.handleMouseClick(msg)

	case tea.MouseWheelMsg:
		if m.screen == screenBrowser {
			step := 3
			if msg.Button == tea.MouseWheelUp {
				step = -3
			}
			m.browser.move(step)
		}
		return m, nil

	case dirReadMsg:
		if m.screen == screenBrowser {
			m.browser.applyDirRead(msg)
		}
		return m, nil

	case selectionReadyMsg:
		m.browser.loading = false
		if msg.err != nil {
			m.browser.err = msg.err.Error()
			return m, nil
		}
		if msg.sel.TotalSize > m.cfg.MaxSize {
			m.browser.err = fmt.Sprintf("選取的檔案共 %s，超過伺服器上限 %s", humanBytes(msg.sel.TotalSize), humanBytes(m.cfg.MaxSize))
			return m, nil
		}
		m.browser.err = ""
		m.options = newOptionsModel(m.cfg, msg.sel, m.width)
		m.screen = screenOptions
		return m, m.options.setFocus(focusLink)

	case configsLoadedMsg:
		m.loading = false
		m.client = msg.client
		m.cfg = msg.cfg
		m.connect.err = ""

		if !msg.cfg.AllowUnauthenticatedShares {
			m.connect.err = "伺服器未開啟匿名上傳（security.allowUnauthenticatedShares）。請管理員開啟後再試。"
			return m, nil
		}

		if m.fileArg != "" {
			return m.openArg(m.fileArg)
		}

		m.browser = newBrowserModel(m.startDir, m.width, m.height)
		m.screen = screenBrowser
		return m, m.browser.initCmd()

	case configsErrMsg:
		m.loading = false
		m.connect.err = msg.err.Error()
		return m, nil

	case idTakenMsg:
		m.loading = false
		m.options.err = fmt.Sprintf("連結 %q 已被使用，請換一個（Ctrl+G 可重新產生）", msg.id)
		return m, m.options.setFocus(focusLink)

	case createErrMsg:
		m.loading = false
		m.options.err = msg.err.Error()
		return m, nil

	case shareCreatedMsg:
		m.loading = false
		files := m.options.sel.toAPI()
		m.upload = newUploadModel(
			msg.id,
			files,
			m.options.sel.TotalSize,
			m.cfg.ChunkSize,
			m.width,
		)
		m.progressCh = make(chan progressMsg, 32)
		ctx, cancel := context.WithCancel(context.Background())
		m.uploadCancel = cancel
		m.screen = screenUpload
		return m, tea.Batch(
			uploadCmd(ctx, m.client, m.upload, m.progressCh),
			waitProgress(m.progressCh),
		)

	case progressMsg:
		if m.screen != screenUpload || m.progressCh == nil {
			return m, nil
		}
		m.upload.updateProgress(msg)
		return m, waitProgress(m.progressCh)

	case uploadDoneMsg:
		m.uploadCancel = nil
		m.progressCh = nil
		m.screen = screenDone
		m.done = doneModel{
			shareID:   m.upload.shareID,
			fileSize:  m.upload.total,
			fileCount: len(m.upload.files),
		}
		if errors.Is(msg.err, context.Canceled) {
			m.done.canceled = true
			return m, nil
		}
		if msg.err != nil {
			m.done.err = msg.err
			return m, nil
		}
		m.done.link = strings.TrimRight(m.cfg.AppURL, "/") + "/s/" + m.upload.shareID
		return m, nil
	}

	// Cursor blink and other non-key messages still need to reach the focused
	// text input.
	switch m.screen {
	case screenConnect:
		var cmd tea.Cmd
		m.connect.input, cmd = m.connect.input.Update(msg)
		return m, cmd
	case screenOptions:
		var cmd tea.Cmd
		m.options, cmd = m.options.updateFocused(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) startConnect() (tea.Model, tea.Cmd) {
	server := strings.TrimSpace(m.connect.input.Value())
	if server == "" {
		m.connect.err = "請輸入伺服器網址"
		return m, nil
	}
	m.connect.err = ""
	m.loading = true
	return m, fetchConfigsCmd(server)
}

// openArg handles a file or directory passed on the command line.
func (m Model) openArg(path string) (tea.Model, tea.Cmd) {
	info, err := os.Stat(path)
	if err != nil {
		return m.browserWithError(fmt.Sprintf("讀取 %s 失敗: %v", path, err))
	}
	if info.IsDir() {
		m.browser = newBrowserModel(filepath.Dir(path), m.width, m.height)
		m.browser.selected[path] = true
		m.screen = screenBrowser
		return m, m.browser.initCmd()
	}
	if !info.Mode().IsRegular() {
		return m.browserWithError(fmt.Sprintf("%s 不是一般檔案", path))
	}
	if info.Size() > m.cfg.MaxSize {
		return m.browserWithError(fmt.Sprintf("檔案 %s 超過伺服器上限 %s", humanBytes(info.Size()), humanBytes(m.cfg.MaxSize)))
	}
	sel := selection{
		Files:     []selectedFile{{Path: path, Name: filepath.Base(path), Size: info.Size()}},
		TotalSize: info.Size(),
		Roots:     []string{path},
	}
	m.options = newOptionsModel(m.cfg, sel, m.width)
	m.screen = screenOptions
	return m, m.options.setFocus(focusLink)
}

func (m Model) browserWithError(message string) (tea.Model, tea.Cmd) {
	m.browser = newBrowserModel(m.startDir, m.width, m.height)
	m.browser.err = message
	m.screen = screenBrowser
	return m, m.browser.initCmd()
}

func (m Model) updateBrowser(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		m.browser.move(-1)
	case "down", "j":
		m.browser.move(1)
	case "pgup", "ctrl+b":
		m.browser.move(-m.browser.visibleRows())
	case "pgdown", "ctrl+f":
		m.browser.move(m.browser.visibleRows())
	case "home", "g":
		m.browser.cursor = 0
		m.browser.ensureVisible()
	case "end", "G":
		if len(m.browser.entries) > 0 {
			m.browser.cursor = len(m.browser.entries) - 1
			m.browser.ensureVisible()
		}
	case "right", "l":
		if e := m.browser.highlighted(); e != nil && e.IsDir {
			return m, m.browser.enter(e.Path)
		}
	case "left", "h", "backspace":
		return m, m.browser.parent()
	case "enter":
		return m.activateBrowserEntry()
	case "space":
		m.browser.toggleMark()
	case ".":
		m.browser.showHidden = !m.browser.showHidden
		m.browser.loading = true
		m.browser.err = ""
		return m, readDirCmd(m.browser.cwd, m.browser.showHidden)
	case "~":
		return m, m.browser.enter(homeDir())
	case "tab":
		return m.finishBrowser()
	case "esc":
		if len(m.browser.selected) > 0 {
			m.browser.selected = map[string]bool{}
			m.browser.err = ""
		}
	}
	return m, nil
}

func (m Model) activateBrowserEntry() (tea.Model, tea.Cmd) {
	e := m.browser.highlighted()
	if e == nil {
		return m, nil
	}
	if e.IsDir {
		return m, m.browser.enter(e.Path)
	}
	m.browser.toggleMark()
	return m, nil
}

func (m Model) finishBrowser() (tea.Model, tea.Cmd) {
	paths := m.browser.selectedPaths()
	if len(paths) == 0 {
		if e := m.browser.highlighted(); e != nil {
			paths = []string{e.Path}
		}
	}
	if len(paths) == 0 {
		m.browser.err = "請先選取檔案或資料夾"
		return m, nil
	}
	m.browser.err = ""
	m.browser.loading = true
	return m, expandSelectionCmd(paths)
}

func (m Model) updateOptions(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	options, cmd, action := m.options.update(msg)
	m.options = options

	switch action {
	case optionsBack:
		m.options.blurAll()
		m.screen = screenBrowser
		return m, nil
	case optionsStart:
		return m.startShare()
	}
	return m, cmd
}

func (m Model) startShare() (tea.Model, tea.Cmd) {
	req, err := m.options.validate()
	if err != nil {
		m.options.err = err.Error()
		return m, nil
	}
	m.options.err = ""
	m.loading = true
	return m, checkAndCreateCmd(m.client, req)
}

func (m Model) updateDone(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc", "enter":
		return m, tea.Quit
	case "c":
		m.copyDoneLink()
		return m, nil
	}
	return m, nil
}

func (m *Model) copyDoneLink() {
	if m.done.link == "" {
		return
	}
	if err := copyOSC52(m.done.link); err == nil {
		m.done.copied = true
	}
}

func (m Model) handleMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if msg.Button != tea.MouseLeft {
		return m, nil
	}

	switch m.screen {
	case screenBrowser:
		row := msg.Y - browserEntriesTop
		rows := m.browser.visibleRows()
		if row >= 0 && row < rows {
			idx := m.browser.offset + row
			if idx < len(m.browser.entries) && m.browser.clickRow(idx) {
				return m.activateBrowserEntry()
			}
			return m, nil
		}
		if msg.Y == m.browser.nextButtonY() {
			return m.finishBrowser()
		}
	case screenOptions:
		return m.optionsClick(msg.Y)
	case screenDone:
		if msg.Y == doneLinkY && m.done.link != "" {
			m.copyDoneLink()
		}
	}
	return m, nil
}

func (m Model) optionsClick(y int) (tea.Model, tea.Cmd) {
	switch y - contentTop {
	case 3:
		return m, m.options.setFocus(focusLink)
	case 5:
		return m, m.options.setFocus(focusExpN)
	case 6:
		return m, m.options.setFocus(focusUnit)
	case 7:
		m.options.toggleNever()
		return m, m.options.setFocus(focusNever)
	case 8:
		return m, m.options.setFocus(focusPassword)
	case 9:
		return m, m.options.setFocus(focusPassword2)
	case 10:
		return m, m.options.setFocus(focusMaxViews)
	case 11:
		return m, m.options.setFocus(focusName)
	case 12:
		return m, m.options.setFocus(focusDescription)
	}
	if y == m.options.startButtonY(m.width) {
		m.options.setFocus(focusStart)
		return m.startShare()
	}
	return m, nil
}

func (m Model) View() tea.View {
	var content string
	switch m.screen {
	case screenConnect:
		content = m.connect.view(m.width)
	case screenBrowser:
		content = m.browser.view()
	case screenOptions:
		content = m.options.view(m.width)
	case screenUpload:
		content = m.upload.view(m.width)
	case screenDone:
		content = m.done.view(m.width)
	}

	if m.loading {
		switch m.screen {
		case screenConnect:
			content += "\n\n" + dimStyle.Render("讀取伺服器設定中…")
		case screenOptions:
			content += "\n\n" + dimStyle.Render("建立分享中…")
		}
	}

	full := m.header() + "\n\n" + content + "\n\n" + m.footer()
	view := tea.NewView(full)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	return view
}

func (m Model) header() string {
	line := titleStyle.Render("Pingvin Share X") + subtitleStyle.Render("  匿名上傳")
	if m.cfg != nil {
		line += dimStyle.Render("  ·  " + m.cfg.AppURL)
	}
	return line
}

func (m Model) footer() string {
	switch m.screen {
	case screenConnect:
		return dimStyle.Render("Enter 連線  ·  Ctrl+C 離開")
	case screenBrowser:
		return dimStyle.Render("Space 選取  ·  Enter 進入/選取  ·  → 進入  ·  ← 上層  ·  . 隱藏檔  ·  Tab 下一步  ·  Ctrl+C 離開")
	case screenOptions:
		return dimStyle.Render("Tab 切換  ·  ←/→ 單位  ·  Space 永久  ·  Ctrl+G 重產連結  ·  Esc 返回")
	case screenUpload:
		return dimStyle.Render("Esc 取消  ·  Ctrl+C 離開")
	case screenDone:
		if m.done.link != "" && m.done.err == nil && !m.done.canceled {
			return dimStyle.Render("c 或點連結複製  ·  q 離開")
		}
		return dimStyle.Render("q 離開")
	default:
		return ""
	}
}

func fetchConfigsCmd(server string) tea.Cmd {
	return func() tea.Msg {
		client, err := api.NewClient(server)
		if err != nil {
			return configsErrMsg{err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cfg, err := client.FetchConfigs(ctx)
		if err != nil {
			return configsErrMsg{err: err}
		}
		return configsLoadedMsg{client: client, cfg: cfg}
	}
}

func checkAndCreateCmd(client *api.Client, req api.CreateShareRequest) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		// Best effort pre-check. If it fails (for example due to throttling),
		// CreateShare still validates the id server side.
		if ok, err := client.CheckShareID(ctx, req.ID); err == nil && !ok {
			return idTakenMsg{id: req.ID}
		}

		id, err := client.CreateShare(ctx, req)
		if err != nil {
			return createErrMsg{err: err}
		}
		return shareCreatedMsg{id: id}
	}
}
