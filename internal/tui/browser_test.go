package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func browserTestModel(t *testing.T) (Model, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "a.txt"), "hi")

	entries, err := readEntries(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	m := Model{screen: screenBrowser, width: 100, height: 30, cfg: testConfig()}
	m.browser = newBrowserModel(dir, m.width, m.height)
	m.browser.entries = entries
	return m, dir
}

func TestBrowserMouseClickAndDoubleClick(t *testing.T) {
	m, dir := browserTestModel(t)
	// entries are sorted: 0 = sub/, 1 = a.txt
	fileRow := browserEntriesTop + 1

	res, _ := m.Update(tea.MouseClickMsg{X: 5, Y: fileRow, Button: tea.MouseLeft})
	m = res.(Model)
	if m.browser.cursor != 1 {
		t.Fatalf("single click cursor = %d, want 1", m.browser.cursor)
	}
	if m.browser.selected[filepath.Join(dir, "a.txt")] {
		t.Fatal("single click should only move the cursor")
	}

	res, _ = m.Update(tea.MouseClickMsg{X: 5, Y: fileRow, Button: tea.MouseLeft})
	m = res.(Model)
	if !m.browser.selected[filepath.Join(dir, "a.txt")] {
		t.Fatal("double click should mark the file")
	}

	dirRow := browserEntriesTop
	res, _ = m.Update(tea.MouseClickMsg{X: 5, Y: dirRow, Button: tea.MouseLeft})
	m = res.(Model)
	res, cmd := m.Update(tea.MouseClickMsg{X: 5, Y: dirRow, Button: tea.MouseLeft})
	m = res.(Model)
	if m.browser.cwd != filepath.Join(dir, "sub") {
		t.Fatalf("cwd = %q", m.browser.cwd)
	}
	if cmd == nil {
		t.Fatal("entering a directory should return a read command")
	}
}

func TestBrowserMouseNextButton(t *testing.T) {
	m, dir := browserTestModel(t)
	m.browser.selected[filepath.Join(dir, "a.txt")] = true

	res, cmd := m.Update(tea.MouseClickMsg{X: 2, Y: m.browser.nextButtonY(), Button: tea.MouseLeft})
	m = res.(Model)
	if cmd == nil || !m.browser.loading {
		t.Fatalf("next button should start selection expansion, loading=%v cmd=%v", m.browser.loading, cmd != nil)
	}
	msg, ok := cmd().(selectionReadyMsg)
	if !ok {
		t.Fatalf("unexpected message %T", cmd())
	}
	if msg.err != nil || len(msg.sel.Files) != 1 || msg.sel.Files[0].Name != "a.txt" {
		t.Errorf("selection = %+v err=%v", msg.sel, msg.err)
	}
}

func TestBrowserMouseWheel(t *testing.T) {
	m, _ := browserTestModel(t)
	m.browser.move(1)
	if m.browser.cursor != 1 {
		t.Fatalf("cursor = %d", m.browser.cursor)
	}
	res, _ := m.Update(tea.MouseWheelMsg{X: 1, Y: 5, Button: tea.MouseWheelUp})
	m = res.(Model)
	if m.browser.cursor != 0 {
		t.Errorf("wheel up cursor = %d, want 0", m.browser.cursor)
	}
}

func TestOptionsMouseClickFocus(t *testing.T) {
	cfg := testConfig()
	m := Model{screen: screenOptions, width: 100, height: 30, cfg: cfg, options: newTestOptions(cfg)}

	res, _ := m.Update(tea.MouseClickMsg{X: 2, Y: contentTop + 11, Button: tea.MouseLeft})
	m = res.(Model)
	if m.options.focus != focusName {
		t.Errorf("click name row focus = %d, want %d", m.options.focus, focusName)
	}

	res, _ = m.Update(tea.MouseClickMsg{X: 2, Y: contentTop + 7, Button: tea.MouseLeft})
	m = res.(Model)
	if !m.options.never {
		t.Error("click never row should toggle it")
	}
}

func TestBrowserSpaceKeyMarks(t *testing.T) {
	m, dir := browserTestModel(t)
	res, _ := m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	m = res.(Model)
	if !m.browser.selected[filepath.Join(dir, "sub")] {
		t.Error("space should mark the highlighted directory")
	}
}

func TestOptionsSpaceKeyTogglesNever(t *testing.T) {
	cfg := testConfig()
	m := Model{screen: screenOptions, width: 100, height: 30, cfg: cfg, options: newTestOptions(cfg)}
	m.options.setFocus(focusNever)
	res, _ := m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	m = res.(Model)
	if !m.options.never {
		t.Error("space on the never row should toggle it")
	}
}

func TestInitAutoConnectsWhenServerGiven(t *testing.T) {
	m := New("https://share.example.com", "")
	if !m.loading {
		t.Fatal("server flag should start in loading state")
	}
	if m.Init() == nil {
		t.Fatal("Init should return a fetch command when server is set")
	}

	empty := New("", "")
	if empty.loading {
		t.Fatal("empty server should wait for user input")
	}
}
