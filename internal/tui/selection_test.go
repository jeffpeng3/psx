package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestExpandSelectionFolder(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "photos")
	writeFile(t, filepath.Join(folder, "a.txt"), "hello")
	writeFile(t, filepath.Join(folder, "2026", "b.bin"), "0123456789")
	writeFile(t, filepath.Join(folder, "empty"), "")
	if err := os.MkdirAll(filepath.Join(folder, "emptydir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(folder, "a.txt"), filepath.Join(folder, "link.txt")); err != nil {
		t.Fatal(err)
	}

	sel, err := expandSelection([]string{folder})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range sel.Files {
		names = append(names, f.Name)
	}
	want := []string{"photos/2026/b.bin", "photos/a.txt", "photos/empty"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("names = %v, want %v", names, want)
	}
	if sel.TotalSize != 15 {
		t.Errorf("total = %d, want 15", sel.TotalSize)
	}
	if sel.FolderCount != 1 {
		t.Errorf("folder count = %d", sel.FolderCount)
	}
}

func TestExpandSelectionDedupesFileInsideFolder(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "photos")
	file := filepath.Join(folder, "a.txt")
	writeFile(t, file, "hello")

	sel, err := expandSelection([]string{file, folder})
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Files) != 1 {
		t.Fatalf("files = %+v", sel.Files)
	}
	if sel.Files[0].Name != "photos/a.txt" || sel.TotalSize != 5 {
		t.Errorf("selection = %+v", sel.Files[0])
	}
}

func TestExpandSelectionDuplicateBasename(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a", "same.txt")
	b := filepath.Join(root, "b", "same.txt")
	writeFile(t, a, "a")
	writeFile(t, b, "b")

	if _, err := expandSelection([]string{a, b}); err == nil {
		t.Error("two directly selected files with the same name should be rejected")
	}
}

func TestExpandSelectionEmptyFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := expandSelection([]string{filepath.Join(root, "empty")}); err == nil {
		t.Error("empty folder should be rejected")
	}
}
