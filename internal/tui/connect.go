package tui

import (
	"charm.land/bubbles/v2/textinput"
)

type connectModel struct {
	input textinput.Model
	err   string
}

func newConnectModel(server string, width int) connectModel {
	in := textinput.New()
	in.Prompt = "› "
	in.Placeholder = "https://share.example.com"
	in.CharLimit = 300
	in.SetValue(server)
	in.SetWidth(inputWidth(width))
	return connectModel{input: in}
}

func (c *connectModel) setWidth(width int) {
	c.input.SetWidth(inputWidth(width))
}

func inputWidth(width int) int {
	w := width - 12
	if w < 24 {
		w = 24
	}
	if w > 64 {
		w = 64
	}
	return w
}

func (c connectModel) view(width int) string {
	var b []string
	b = append(b, titleStyle.Render("連線到伺服器"))
	b = append(b, subtitleStyle.Render("輸入伺服器網址，不需要登入。"))
	b = append(b, "")
	b = append(b, focusLabelStyle.Render("伺服器 URL"))
	b = append(b, c.input.View())
	b = append(b, "")

	if c.err != "" {
		b = append(b, errorStyle.Render(wrapText(c.err, width-2)))
		b = append(b, "")
	}
	return joinLines(b)
}

func joinLines(lines []string) string {
	out := ""
	for i, line := range lines {
		if i > 0 {
			out += "\n"
		}
		out += line
	}
	return out
}
