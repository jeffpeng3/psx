package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"psx/internal/api"
)

const (
	focusLink = iota
	focusExpN
	focusUnit
	focusNever
	focusPassword
	focusPassword2
	focusMaxViews
	focusName
	focusDescription
	focusStart
	focusCount
)

type unitOption struct {
	unit  string
	label string
}

var expirationUnits = []unitOption{
	{"minute", "分鐘"},
	{"hour", "小時"},
	{"day", "天"},
	{"week", "週"},
	{"month", "個月"},
	{"year", "年"},
}

type optionsAction int

const (
	optionsNone optionsAction = iota
	optionsBack
	optionsStart
)

type optionsModel struct {
	cfg *api.PublicConfig
	sel selection

	link        textinput.Model
	expN        textinput.Model
	password    textinput.Model
	password2   textinput.Model
	maxViews    textinput.Model
	name        textinput.Model
	description textinput.Model

	unit  int
	never bool
	focus int
	err   string
}

func newOptionsModel(cfg *api.PublicConfig, sel selection, width int) optionsModel {
	idLen := cfg.ShareIDLength
	if idLen < 3 {
		idLen = 8
	}

	def := defaultExpiration(cfg)

	o := optionsModel{
		cfg:         cfg,
		sel:         sel,
		unit:        unitIndex(def.Unit),
		link:        newTextInput("my-share", width, 50),
		expN:        newTextInput(strconv.Itoa(def.Value), width, 5),
		password:    newTextInput("留空表示不設密碼", width, 100),
		password2:   newTextInput("再輸入一次密碼", width, 100),
		maxViews:    newTextInput("留空表示不限次數", width, 9),
		name:        newTextInput("選填，3 到 30 字元", width, 30),
		description: newTextInput("選填，最多 512 字元", width, 512),
	}
	o.link.SetValue(api.GenerateShareID(idLen))
	o.password.EchoMode = textinput.EchoPassword
	o.password.EchoCharacter = '•'
	o.password2.EchoMode = textinput.EchoPassword
	o.password2.EchoCharacter = '•'
	o.setWidth(width)
	return o
}

func newTextInput(placeholder string, width, limit int) textinput.Model {
	in := textinput.New()
	in.Prompt = "› "
	in.Placeholder = placeholder
	in.CharLimit = limit
	in.SetWidth(inputWidth(width))
	return in
}

func unitIndex(unit string) int {
	for i, u := range expirationUnits {
		if u.unit == unit {
			return i
		}
	}
	return 2 // days
}

func (o *optionsModel) setWidth(width int) {
	w := inputWidth(width)
	for _, in := range o.inputs() {
		in.SetWidth(w)
	}
}

func (o *optionsModel) inputs() []*textinput.Model {
	return []*textinput.Model{
		&o.link, &o.expN, &o.password, &o.password2,
		&o.maxViews, &o.name, &o.description,
	}
}

func (o *optionsModel) setFocus(focus int) tea.Cmd {
	if focus < 0 {
		focus = focusCount - 1
	}
	if focus >= focusCount {
		focus = 0
	}
	o.focus = focus

	focusable := map[int]*textinput.Model{
		focusLink:        &o.link,
		focusExpN:        &o.expN,
		focusPassword:    &o.password,
		focusPassword2:   &o.password2,
		focusMaxViews:    &o.maxViews,
		focusName:        &o.name,
		focusDescription: &o.description,
	}

	var cmd tea.Cmd
	for idx, in := range focusable {
		if idx == focus {
			cmd = in.Focus()
		} else {
			in.Blur()
		}
	}
	return cmd
}

func (o *optionsModel) blurAll() {
	for _, in := range o.inputs() {
		in.Blur()
	}
}

func (o optionsModel) update(msg tea.Msg) (optionsModel, tea.Cmd, optionsAction) {
	key, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		var cmd tea.Cmd
		o, cmd = o.updateFocused(msg)
		return o, cmd, optionsNone
	}

	o.err = ""
	switch key.String() {
	case "esc":
		return o, nil, optionsBack
	case "tab", "down":
		return o, o.setFocus(o.focus + 1), optionsNone
	case "shift+tab", "up":
		return o, o.setFocus(o.focus - 1), optionsNone
	case "enter":
		switch o.focus {
		case focusStart:
			return o, nil, optionsStart
		case focusNever:
			o.toggleNever()
			return o, nil, optionsNone
		default:
			return o, o.setFocus(o.focus + 1), optionsNone
		}
	case "left":
		if o.focus == focusUnit {
			o.cycleUnit(-1)
		}
		return o, nil, optionsNone
	case "right":
		if o.focus == focusUnit {
			o.cycleUnit(1)
		}
		return o, nil, optionsNone
	case "ctrl+g":
		idLen := o.cfg.ShareIDLength
		if idLen < 3 {
			idLen = 8
		}
		o.link.SetValue(api.GenerateShareID(idLen))
		o.err = ""
		return o, nil, optionsNone
	case "space":
		if o.focus == focusNever {
			o.toggleNever()
			return o, nil, optionsNone
		}
	}

	if o.focus == focusStart || o.focus == focusUnit || o.focus == focusNever {
		return o, nil, optionsNone
	}

	var cmd tea.Cmd
	o, cmd = o.updateFocused(msg)
	return o, cmd, optionsNone
}

func (o optionsModel) updateFocused(msg tea.Msg) (optionsModel, tea.Cmd) {
	var cmd tea.Cmd
	switch o.focus {
	case focusLink:
		o.link, cmd = o.link.Update(msg)
	case focusExpN:
		o.expN, cmd = o.expN.Update(msg)
	case focusPassword:
		o.password, cmd = o.password.Update(msg)
	case focusPassword2:
		o.password2, cmd = o.password2.Update(msg)
	case focusMaxViews:
		o.maxViews, cmd = o.maxViews.Update(msg)
	case focusName:
		o.name, cmd = o.name.Update(msg)
	case focusDescription:
		o.description, cmd = o.description.Update(msg)
	}
	return o, cmd
}

func (o *optionsModel) toggleNever() {
	if o.cfg.MaxExpiration.Value != 0 {
		o.err = fmt.Sprintf("伺服器限制最長期限為 %s，不能選永久", o.cfg.MaxExpiration.Label())
		return
	}
	o.never = !o.never
	o.err = ""
}

func (o *optionsModel) cycleUnit(delta int) {
	o.unit = (o.unit + delta + len(expirationUnits)) % len(expirationUnits)
}

func (o optionsModel) validate() (api.CreateShareRequest, error) {
	req := api.CreateShareRequest{
		ID:         strings.TrimSpace(o.link.Value()),
		Recipients: []string{},
		Size:       o.sel.TotalSize,
	}

	if err := api.ValidateShareID(req.ID); err != nil {
		return req, err
	}

	if o.never {
		if o.cfg.MaxExpiration.Value != 0 {
			return req, fmt.Errorf("伺服器不允許永久分享，最長 %s", o.cfg.MaxExpiration.Label())
		}
		req.Expiration = "never"
	} else if raw := strings.TrimSpace(o.expN.Value()); raw == "" {
		ts := defaultExpiration(o.cfg)
		if o.cfg.MaxExpiration.Value != 0 {
			now := time.Now()
			if ts.AddTo(now).After(o.cfg.MaxExpiration.AddTo(now)) {
				return req, fmt.Errorf("伺服器預設期限 %s 超過上限 %s，請自行輸入期限", ts.Label(), o.cfg.MaxExpiration.Label())
			}
		}
		req.Expiration = ts.APIString()
	} else {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return req, errors.New("期限請輸入正整數，或留空使用伺服器預設")
		}
		ts := api.Timespan{Value: n, Unit: expirationUnits[o.unit].unit}
		if o.cfg.MaxExpiration.Value != 0 {
			now := time.Now()
			if ts.AddTo(now).After(o.cfg.MaxExpiration.AddTo(now)) {
				return req, fmt.Errorf("期限不可超過伺服器上限 %s", o.cfg.MaxExpiration.Label())
			}
		}
		req.Expiration = ts.APIString()
	}

	password := o.password.Value()
	if password != "" {
		if utf8.RuneCountInString(password) < 3 {
			return req, errors.New("密碼至少需要 3 個字元")
		}
		if password != o.password2.Value() {
			return req, errors.New("兩次輸入的密碼不一致")
		}
	}

	views := 0
	if raw := strings.TrimSpace(o.maxViews.Value()); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return req, errors.New("訪問次數上限請輸入正整數")
		}
		views = n
	}

	name := strings.TrimSpace(o.name.Value())
	if name != "" {
		if n := utf8.RuneCountInString(name); n < 3 || n > 30 {
			return req, errors.New("名稱需為 3 到 30 個字元")
		}
		req.Name = name
	}

	description := strings.TrimSpace(o.description.Value())
	if utf8.RuneCountInString(description) > 512 {
		return req, errors.New("描述最多 512 個字元")
	}
	req.Description = description

	if password != "" || views > 0 {
		req.Security = &api.Security{Password: password, MaxViews: views}
	}

	return req, nil
}

func (o optionsModel) view(width int) string {
	var b []string
	b = append(b, titleStyle.Render("分享選項"))
	b = append(b, subtitleStyle.Render(truncate(o.summary(), width-2)))
	b = append(b, "")

	labelWidth := 14
	b = append(b, o.row("連結", o.link, focusLink, labelWidth))
	b = append(b, dimStyle.Render("               "+o.preview(width)))
	b = append(b, o.row("期限", o.expN, focusExpN, labelWidth))
	b = append(b, o.unitRow(labelWidth))
	b = append(b, o.neverRow(labelWidth))
	b = append(b, o.row("密碼", o.password, focusPassword, labelWidth))
	b = append(b, o.row("確認密碼", o.password2, focusPassword2, labelWidth))
	b = append(b, o.row("訪問次數上限", o.maxViews, focusMaxViews, labelWidth))
	b = append(b, o.row("名稱", o.name, focusName, labelWidth))
	b = append(b, o.row("描述", o.description, focusDescription, labelWidth))
	b = append(b, "")

	if o.err != "" {
		b = append(b, errorStyle.Render(wrapText(o.err, width-2)))
		b = append(b, "")
	}

	if o.focus == focusStart {
		b = append(b, buttonStyle.Render("開始上傳"))
	} else {
		b = append(b, buttonBlurStyle.Render("開始上傳"))
	}
	return joinLines(b)
}

func (o optionsModel) startButtonY(width int) int {
	line := 14
	if o.err != "" {
		line += 1 + lipgloss.Height(wrapText(o.err, width-2))
	}
	return contentTop + line
}

func (o optionsModel) summary() string {
	if len(o.sel.Files) == 1 {
		return fmt.Sprintf("%s  ·  %s", o.sel.Files[0].Name, humanBytes(o.sel.TotalSize))
	}
	label := fmt.Sprintf("%d 個檔案", len(o.sel.Files))
	if o.sel.FolderCount > 0 {
		label += fmt.Sprintf("（%d 個資料夾）", o.sel.FolderCount)
	}
	return fmt.Sprintf("%s  ·  %s", label, humanBytes(o.sel.TotalSize))
}

func (o optionsModel) row(label string, in textinput.Model, focus, labelWidth int) string {
	l := labelStyle.Width(labelWidth)
	if o.focus == focus {
		l = focusLabelStyle.Width(labelWidth)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, l.Render(label), in.View())
}

func (o optionsModel) unitRow(labelWidth int) string {
	l := labelStyle.Width(labelWidth)
	if o.focus == focusUnit {
		l = focusLabelStyle.Width(labelWidth)
	}
	value := expirationUnits[o.unit].label
	if o.never {
		return l.Render("期限單位") + dimStyle.Render("（已選永久）")
	}
	line := l.Render("期限單位") + "◀ " + valueStyle.Render(value) + " ▶"
	if strings.TrimSpace(o.expN.Value()) == "" {
		line += dimStyle.Render(fmt.Sprintf("（留空 = 伺服器預設 %s）", defaultExpiration(o.cfg).Label()))
	}
	return line
}

func defaultExpiration(cfg *api.PublicConfig) api.Timespan {
	ts := cfg.DefaultExpiration
	if ts.Value <= 0 || ts.Unit == "" {
		ts = api.Timespan{Value: 7, Unit: "day"}
	}
	return ts
}

func (o optionsModel) neverRow(labelWidth int) string {
	l := labelStyle.Width(labelWidth)
	if o.focus == focusNever {
		l = focusLabelStyle.Width(labelWidth)
	}
	mark := "[ ]"
	if o.never {
		mark = "[x]"
	}
	line := l.Render("永久有效") + mark
	if o.cfg.MaxExpiration.Value != 0 {
		line += dimStyle.Render(fmt.Sprintf("（伺服器上限 %s）", o.cfg.MaxExpiration.Label()))
	}
	return line
}

func (o optionsModel) preview(width int) string {
	link := strings.TrimSpace(o.link.Value())
	if link == "" {
		link = "<id>"
	}
	return truncate(o.cfg.AppURL+"/s/"+link, width-18)
}

func truncate(s string, width int) string {
	if width <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	if width <= 1 {
		return string(r[:width])
	}
	return string(r[:width-1]) + "…"
}
