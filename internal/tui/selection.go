package tui

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"psx/internal/api"
)

type selectedFile struct {
	Path string
	Name string
	Size int64
}

type selection struct {
	Files       []selectedFile
	TotalSize   int64
	FolderCount int
	Roots       []string
}

func (s selection) toAPI() []api.FileUpload {
	files := make([]api.FileUpload, 0, len(s.Files))
	for _, f := range s.Files {
		files = append(files, api.FileUpload{Path: f.Path, Name: f.Name, Size: f.Size})
	}
	return files
}

type selectionReadyMsg struct {
	sel selection
	err error
}

func expandSelectionCmd(paths []string) tea.Cmd {
	return func() tea.Msg {
		sel, err := expandSelection(paths)
		return selectionReadyMsg{sel: sel, err: err}
	}
}

// expandSelection expands marked files and folders into a flat file list.
// Folder contents keep the folder name as the first path segment, matching the
// web UI's folder upload behavior.
func expandSelection(paths []string) (selection, error) {
	type root struct {
		path  string
		isDir bool
	}
	roots := make([]root, 0, len(paths))
	seenRoot := map[string]bool{}
	for _, path := range paths {
		abs, err := filepath.Abs(path)
		if err != nil {
			return selection{}, err
		}
		if seenRoot[abs] {
			continue
		}
		seenRoot[abs] = true
		info, err := os.Stat(abs)
		if err != nil {
			return selection{}, fmt.Errorf("讀取 %s 失敗: %w", abs, err)
		}
		roots = append(roots, root{path: abs, isDir: info.IsDir()})
	}

	// Directories first so a file that is also inside a marked directory is
	// deduplicated with its folder-relative name.
	sort.SliceStable(roots, func(i, j int) bool {
		if roots[i].isDir != roots[j].isDir {
			return roots[i].isDir
		}
		return roots[i].path < roots[j].path
	})

	var sel selection
	seenFile := map[string]bool{}
	nameOwner := map[string]string{}

	add := func(path, name string, size int64) error {
		if seenFile[path] {
			return nil
		}
		if owner, ok := nameOwner[name]; ok && owner != path {
			return fmt.Errorf("選取的項目有重複檔名 %q，請改用資料夾選取或分批上傳", name)
		}
		seenFile[path] = true
		nameOwner[name] = path
		sel.Files = append(sel.Files, selectedFile{Path: path, Name: name, Size: size})
		sel.TotalSize += size
		return nil
	}

	for _, r := range roots {
		sel.Roots = append(sel.Roots, r.path)
		if !r.isDir {
			info, err := os.Stat(r.path)
			if err != nil {
				return selection{}, err
			}
			if !info.Mode().IsRegular() {
				return selection{}, fmt.Errorf("%s 不是一般檔案", r.path)
			}
			if err := add(r.path, filepath.Base(r.path), info.Size()); err != nil {
				return selection{}, err
			}
			continue
		}

		sel.FolderCount++
		rootBase := filepath.Base(filepath.Clean(r.path))
		if rootBase == string(filepath.Separator) || rootBase == "." {
			rootBase = "root"
		}
		err := filepath.WalkDir(r.path, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type()&fs.ModeSymlink != 0 {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(r.path, path)
			if err != nil {
				return err
			}
			name := filepath.ToSlash(filepath.Join(rootBase, rel))
			return add(path, name, info.Size())
		})
		if err != nil {
			return selection{}, err
		}
	}

	if len(sel.Files) == 0 {
		return selection{}, fmt.Errorf("選取範圍內沒有檔案")
	}
	sort.Slice(sel.Files, func(i, j int) bool { return sel.Files[i].Name < sel.Files[j].Name })
	return sel, nil
}

func isHiddenName(name string) bool {
	return strings.HasPrefix(name, ".")
}
